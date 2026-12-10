package ledger

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"time"
)

// transit_venue_evidence.go —— 工单O-81783：venue 原生账单凭据驱动的
// intent 部分结清。净持仓镜像在 earn→funding→trading→funding 循环链中
// 会互抵成双零；type75/76/130/131 的 fin_venue_bill 行才是赎回/划转
// 实际发生证据。本件只做归因不另写 cashflow（记账仍归 mirror/bills 既有
// 分工），evidence 落 bill id 防同一凭据跨 intent 复用。

type transitEvidenceRow struct {
	id     int64
	billID string
	ts     time.Time
	typ    string
	balChg float64
}

type transitEvidenceSet struct {
	Src []int64 `json:"src"`
	Dst []int64 `json:"dst"`
}

// settleTransitVenueEvidence 按 fin_venue_bill 全局两阶段匹配追
// open/partial/stuck 未闭环 intent 的源/目的侧凭据（O-71140 根修——
// 旧径按 intent 发起时序先到先得+部分额吞证：最老 stuck intent 在
// 24h 窗内把新 intent 的精确同额 bill 当部分凭据消费，#49 抢 #61
// type75 实证）。新径=凭据中心全局匹配：
//
//	阶段一 精确/近精确——bill |bal_chg|≈intent.amt（≤tol）且时序
//	  距离 |bill.ts−initiated_at| 最近者优先（并列 bill.id→intent.id
//	  定序）；一 bill 一户一证、一 intent 侧一证即满；
//	阶段二 剩余缺口部分额 FIFO——无更精确候选时才按旧 allocate
//	  语义（abs>need+0.5 跳/0.5 尘埃界/窗双界）补证；
//	重归因——open/partial/stuck 凭据每拍全量重算（closed/超龄
//	  stuck/无凭据型 intent 的已存证据=冻结锁定不参竞），错配
//	  随拍自愈；id 集变化落 ops_event transit_reattr 审计锚，
//	  不静默 UPDATE 成看似从未错误。
//
// 本件只做归因不另写 cashflow（记账仍归 mirror/bills 既有分工），
// evidence 落 bill id 防同一凭据跨 intent 复用。
func (r *Runner) settleTransitVenueEvidence(ctx context.Context, intents []transitIntent, tol float64) {
	if len(intents) == 0 {
		return
	}
	// 凭据扫描窗下界=最老「仍可能复活」intent 发起时点。stuck 恒留在
	// openTransitIntents 集内（closeTransitIntents 仍可闭环），但超龄
	// stuck 的 venue 结算早已出窗——赎回/划转异步到账以小时计，72h
	// 外再出现的同额 bill 属新事件非旧 intent 凭据。若让最老 stuck
	// 永久撑窗，fin_venue_bill（含 /account/bills 高量行）全表龄扫描
	// 每拍空转——窗龄钉死防膨胀。
	stuckEvidenceHorizon := 72 * time.Hour
	var oldest time.Time
	for _, it := range intents {
		if it.state == "stuck" && time.Since(it.initiatedAt) > stuckEvidenceHorizon {
			continue
		}
		if oldest.IsZero() || it.initiatedAt.Before(oldest) {
			oldest = it.initiatedAt
		}
	}
	// O-100000：oldest 零值（全员超龄 stuck）只免新 bill 扫描窗——
	// 不早退：ownEv/billByID/仲裁尾段仍须跑。72h 界只管新凭据参赛，
	// 不管既有 frozen 锁证归位；frozen bill 全走 ownEv ANY 兜底
	// 不依赖本拍扫描窗。
	var bills []transitEvidenceRow
	billTs := map[int64]time.Time{}
	if !oldest.IsZero() {
		rows, err := r.pool.Query(ctx, `SELECT id,bill_id,ts,type,bal_chg::float8
			FROM fin_venue_bill
			WHERE inst_type='ASSET' AND ccy='USDT'
			AND type IN ('75','76','130','131') AND ts >= $1
			ORDER BY ts,id`, oldest.Add(-2*time.Minute))
		if err != nil {
			r.rej.Inc("recon_probe_failed")
			log.Printf("WARN [ledger] transit venue 凭据读败——本拍让位: %v", err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var b transitEvidenceRow
			if err := rows.Scan(&b.id, &b.billID, &b.ts, &b.typ, &b.balChg); err == nil {
				bills = append(bills, b)
				billTs[b.id] = b.ts
			}
		}
	}
	// bills 空不早退——O-99997：frozen 锁证可全在窗外（ownEv ANY
	// 兜底集），eligible 饿死时仲裁尾段仍须跑；主分配面对空 bills
	// 自然产空集不碍事。
	ownEv := map[int64]transitEvidenceSet{}
	evRows, err := r.pool.Query(ctx, `SELECT id,evidence FROM fin_transit_intent WHERE evidence<>'{}'::jsonb`)
	if err == nil {
		for evRows.Next() {
			var iid int64
			var raw []byte
			var ev transitEvidenceSet
			if err := evRows.Scan(&iid, &raw); err == nil && json.Unmarshal(raw, &ev) == nil {
				ownEv[iid] = ev
			}
		}
		evRows.Close()
	}
	// O-99997：billByID=扫描窗 bills ∪ ownEv 引用 bill ANY 兜底——
	// closed 锁证可在窗外（仲裁 rightful-owner/让渡覆盖/settled 回冲
	// 都要 |bal_chg|），缺行按零额保守处理（nonVenue 方向=保守不丢）。
	billByID := map[int64]transitEvidenceRow{}
	for _, b := range bills {
		billByID[b.id] = b
	}
	var evBillIDs []int64
	for _, ev := range ownEv {
		evBillIDs = append(evBillIDs, append(append([]int64{}, ev.Src...), ev.Dst...)...)
	}
	if len(evBillIDs) > 0 {
		if erows, err := r.pool.Query(ctx, `SELECT id,bill_id,ts,type,bal_chg::float8
			FROM fin_venue_bill WHERE id = ANY($1)`, evBillIDs); err == nil {
			for erows.Next() {
				var b transitEvidenceRow
				if err := erows.Scan(&b.id, &b.billID, &b.ts, &b.typ, &b.balChg); err == nil {
					billByID[b.id] = b
				}
			}
			erows.Close()
		}
	}

	// ── 分区：可重归因集 vs 冻结集 ──
	// eligible=窗内且凭据型可解的 intent（open/partial/stuck——stuck
	// 在 72h 证据界内仍参证，closeTransitIntents 双侧齐可闭环）；
	// 其余 intent（closed/超龄 stuck/op 表外）的已存证据=冻结锁定，
	// bill 永不参竞；eligible 集旧证据只作审计基线——错配必须能释放。
	var items []transitWorkItem
	eligibleIDs := map[int64]bool{}
	for i := range intents {
		it := &intents[i]
		if it.state == "stuck" && time.Since(it.initiatedAt) > stuckEvidenceHorizon {
			continue // 超龄 stuck 不参证——防其以新窗 bill 顶名闭环
		}
		srcType, srcPos, dstType, dstPos, same := transitEvidenceTypes(*it)
		if srcType == "" {
			continue
		}
		items = append(items, transitWorkItem{it: it,
			src: transitSideSpec{srcType, srcPos},
			dst: transitSideSpec{dstType, dstPos}, same: same})
		eligibleIDs[it.id] = true
	}
	// O-100000：items 空不早退——matchTransitExact/主分配环对空集
	// 自然零操作，阶段三仲裁尾段仍须可达（零 eligible+超龄 stuck
	// 饿死形态下 frozen 锁证归位不依赖本拍新 bill 参赛）。
	locked := map[int64]bool{}
	for iid, ev := range ownEv {
		if eligibleIDs[iid] {
			continue
		}
		for _, id := range append(append([]int64{}, ev.Src...), ev.Dst...) {
			locked[id] = true
		}
	}

	// ── 阶段一：精确/近精确全局匹配（matchTransitExact——候选对
	// 时距→bill.id→intent.id 定序贪心分配，产出 exactIDs+takenBill）──
	exactIDs, takenBill := matchTransitExact(items, bills, locked, tol)

	// ── 阶段二+落账：剩余缺口部分额 FIFO（allocate 旧语义原样——
	// used=冻结∪阶段一已配∪本拍已耗，跨 intent 不复用硬约束不变）──
	used := map[int64]bool{}
	for id := range locked {
		used[id] = true
	}
	for id := range takenBill {
		used[id] = true
	}
	starved := false // O-99997：eligible 证据缺侧+结清缺口→触发锁证仲裁
	for ii := range items {
		w := &items[ii]
		it := w.it
		srcSum, srcIDs, _ := allocateTransitEvidence(*it, bills, used,
			exactIDs[ii][0], w.src.typ, w.src.pos, it.amt, tol)
		dstSum, dstIDs, _ := allocateTransitEvidence(*it, bills, used,
			exactIDs[ii][1], w.dst.typ, w.dst.pos, it.amt, tol)
		if w.same {
			// funding→earn 申购 type75 一账同证源/目的两侧：同 bill 可双归，
			// 但跨 intent 仍不得复用。
			for _, id := range srcIDs {
				if !containsI64(dstIDs, id) {
					dstIDs = append(dstIDs, id)
				}
			}
			dstSum = math.Max(dstSum, srcSum)
		}
		old := ownEv[it.id]
		// O-99997 settled↔evidence 回冲：settled=非凭据残量+当前证据
		// 凭据和（reconcileTransitSettled）——旧 math.Max 残迹会让
		// 凭据被释后 settled 留陈旧额（#35 空证据非零 settled 病灶）。
		newSrc := reconcileTransitSettled(it.srcSettled, old.Src, srcSum, billByID, it.amt)
		newDst := reconcileTransitSettled(it.dstSettled, old.Dst, dstSum, billByID, it.amt)
		if (len(srcIDs) == 0 && it.amt-newSrc > tol) ||
			(len(dstIDs) == 0 && it.amt-newDst > tol) {
			starved = true
		}
		state := it.state
		if state == "open" || state == "partial" {
			state = "open"
			if newSrc > tol || newDst > tol {
				state = "partial"
			}
		}
		// last_evidence_at=已归因凭据最新 bill.ts——阶段一精确件不
		// 经 allocate 的 last 回传，须按最终 id 集全量取 ts（stuck
		// 宽限锚=凭据新鲜度，精确归因迟到也要续命）。
		last := it.lastEvidenceAt
		for _, id := range append(append([]int64{}, srcIDs...), dstIDs...) {
			ts, ok := billTs[id]
			if !ok {
				continue
			}
			if last == nil || ts.After(*last) {
				v := ts
				last = &v
			}
		}
		// 内容级比对——旧径只比 ids 长度，同长异 id 错配永不重写。
		if idSetEq(old.Src, srcIDs) && idSetEq(old.Dst, dstIDs) &&
			newSrc == it.srcSettled && newDst == it.dstSettled &&
			state == it.state {
			continue // 无新凭据无重归因
		}
		blob, _ := json.Marshal(transitEvidenceSet{Src: srcIDs, Dst: dstIDs})
		if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
			SET src_settled=$2,dst_settled=$3,state=$4,evidence=$5,last_evidence_at=$6,updated_at=now()
			WHERE id=$1`, it.id, newSrc, newDst, state, blob, last); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit venue 凭据归因写败 #%d: %v", it.id, err)
			continue
		}
		// 审计锚（O-71140 spec③）：已归因 bill 被释/换手=重归因事件——
		// old⊄new（有旧凭据落出新集）才落 ops_event 量表行；纯增量
		// 补证（old⊆new）与首归因（old 空）非错配不审，不刷行。
		if idsReleased(old.Src, srcIDs) || idsReleased(old.Dst, dstIDs) {
			r.auditTransitReattr(ctx, *it, old, srcIDs, dstIDs, newSrc, newDst, state, nil)
		}
		it.srcSettled, it.dstSettled, it.state, it.evidence, it.lastEvidenceAt = newSrc, newDst, state, blob, last
		log.Printf("[ledger] 在途 intent #%d venue凭据结清 src=%.4f dst=%.4f state=%s", it.id, newSrc, newDst, state)
	}
	// ── 阶段三：冻结锁证仲裁（O-99997）——starved eligible 的 rightful
	// bill 被 closed intent 冻结锁死时，按 rightful-owner 判据让渡归位
	// +双边 evidence/settled 同事务重写+审计行；不预断因果窗。
	// 超龄 stuck 同判：72h 界只管新 bill 参赛，不管旧锁证归位——
	// rightful-owner 窗按 bill.ts↔initiated_at 判定与当前龄无关，
	// 部署晚于界外 #35/#41 类存量仍可被让渡救回闭环。
	for i := range intents {
		it := &intents[i]
		if eligibleIDs[it.id] || it.state != "stuck" {
			continue
		}
		srcT, _, _, _, _ := transitEvidenceTypes(*it)
		if srcT == "" {
			continue // op 外 intent 空证据=设计内非饿死
		}
		var ev transitEvidenceSet
		if len(it.evidence) > 0 {
			_ = json.Unmarshal(it.evidence, &ev)
		}
		if len(ev.Src)+len(ev.Dst) > 0 {
			continue
		}
		if it.amt-it.srcSettled > tol || it.amt-it.dstSettled > tol {
			starved = true
			break
		}
	}
	if starved {
		r.arbitrateLockedEvidence(ctx, eligibleIDs, billByID, tol)
	}
}
