package ledger

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"sort"
	"time"
)

// transit_evidence_arbitrate.go —— O-99997：closed intent 冻结证据仲裁让渡。
//
// 病灶（生产实证 #31/#33/#35/#41 互抢链）：settleTransitVenueEvidence 的
// locked 图把非 eligible（closed/超龄/op 外）intent 的已存证据硬排除
// 参竞——错配一旦被 closed intent 冻结即永久锁死，eligible intent 再无
// bill 可配→evidence 空集+settled 残迹（math.Max 保旧额不回冲）= stuck
// 终态。实证链：#31.dst 抓 #33 bill(23348293)→#33 抢 #35(23354929)+
// #41(23365785)→#35/#41 双零饿死；#46 时序靠后恰好自证。
//
// 仲裁径（CTO 裁定收窄面——机器可审计核销，禁手工 SQL 抹平）：
//
//	触发=本拍有 eligible intent 证据缺侧且结清缺口（starved）；
//	候选=非 eligible intent evidence 引用的全部 bill（frozen 锁证）；
//	rightful-owner=bill.ts 落证据窗∧|bal_chg|≈amt（≤tol 精确类——
//	  部分额凭据归属歧义不仲裁）∧spec 匹配的 intent 中 initiated_at
//	  最新者（并列取小 id）；
//	让渡=holder 各侧剩余 evidence 和仍≥amt−tol（闭环不破——同额
//	  type75 双归冗余可释一笔不伤 settled；任一让渡方不达标则整笔
//	  回滚不动）；落账=双边 evidence+settled 同事务重写+audit
//	  transit_reattr 审计行（arb=locked_yield）；
//	settled↔evidence 回冲=reconcileTransitSettled——settled=非凭据
//	  残量（conservation 等）+当前 evidence 凭据和，旧 math.Max 残迹
//	  不再保（空证据非结算事实）。
//
// 不预断 deadline+grace 因果窗（O-71140 已有 initiated+24h 窗且后续
// 19 笔自愈——改窗须 fast-follow 另证）。

// arbitrateLockedEvidence 冻结锁证仲裁尾段（settleTransitVenueEvidence
// items 落账后调用——主循环写后全量重载防旧 ownEv 覆写新证）。
func (r *Runner) arbitrateLockedEvidence(ctx context.Context, eligibleIDs map[int64]bool,
	billByID map[int64]transitEvidenceRow, tol float64) {
	rows, err := r.pool.Query(ctx, `SELECT id,decision_id,op,venue,ccy,amt,
		src_acct,dst_acct,initiated_at,deadline,src_settled,dst_settled,state,evidence,last_evidence_at
		FROM fin_transit_intent`)
	if err != nil {
		r.rej.Inc("recon_probe_failed")
		log.Printf("WARN [ledger] transit 仲裁 intent 全量读败——本拍让位: %v", err)
		return
	}
	defer rows.Close()
	var intents []transitIntent
	idx := map[int64]int{}
	evOf := map[int64]transitEvidenceSet{}
	for rows.Next() {
		var it transitIntent
		var raw []byte
		if err := rows.Scan(&it.id, &it.decisionID, &it.op, &it.venue, &it.ccy, &it.amt,
			&it.srcAcct, &it.dstAcct, &it.initiatedAt, &it.deadline,
			&it.srcSettled, &it.dstSettled, &it.state, &raw, &it.lastEvidenceAt); err != nil {
			continue
		}
		var ev transitEvidenceSet
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &ev)
		}
		evOf[it.id] = ev
		idx[it.id] = len(intents)
		intents = append(intents, it)
	}
	// frozen 锁证=bill 被非 eligible intent evidence 引用（eligible
	// 集证据每拍全量重算不参锁——主循环已结）。
	frozen := map[int64]bool{}
	for iid, ev := range evOf {
		if eligibleIDs[iid] {
			continue
		}
		for _, id := range append(append([]int64{}, ev.Src...), ev.Dst...) {
			frozen[id] = true
		}
	}
	if len(frozen) == 0 {
		return
	}
	// billByID 兜底补齐（frozen id 应已在主流程 ANY 集内——缺失防御）。
	var need []int64
	for id := range frozen {
		if _, ok := billByID[id]; !ok {
			need = append(need, id)
		}
	}
	if len(need) > 0 {
		if rows2, err := r.pool.Query(ctx, `SELECT id,bill_id,ts,type,bal_chg::float8
			FROM fin_venue_bill WHERE id = ANY($1)`, need); err == nil {
			for rows2.Next() {
				var b transitEvidenceRow
				if err := rows2.Scan(&b.id, &b.billID, &b.ts, &b.typ, &b.balChg); err == nil {
					billByID[b.id] = b
				}
			}
			rows2.Close()
		}
	}
	var bl []transitEvidenceRow
	for id := range frozen {
		if b, ok := billByID[id]; ok {
			bl = append(bl, b)
		}
	}
	if len(bl) == 0 {
		return
	}
	// ts 升序处理——先到先得让位次序确定：收方先于让方覆盖校验
	// （#33 先收 23348293 再释 23354929/23365785 链式归位实证形）。
	sort.Slice(bl, func(i, j int) bool { return bl[i].ts.Before(bl[j].ts) })
	origEv := map[int64]transitEvidenceSet{}
	for iid, ev := range evOf {
		origEv[iid] = transitEvidenceSet{
			Src: append([]int64{}, ev.Src...), Dst: append([]int64{}, ev.Dst...)}
	}
	dirty := map[int64]bool{}
	for _, b := range bl {
		owner := rightfulTransitOwner(b, intents, tol)
		if owner == nil {
			continue
		}
		var holders []int64
		for iid, ev := range evOf {
			if containsI64(ev.Src, b.id) || containsI64(ev.Dst, b.id) {
				holders = append(holders, iid)
			}
		}
		if len(holders) == 1 && holders[0] == owner.id {
			continue // 已归位
		}
		// 让渡覆盖闸：每让方（holder≠owner）移除本 bill 后各侧
		// evidence 和仍≥amt−tol——任一不达标整笔回滚不动。
		okAll := true
		for _, hid := range holders {
			if hid == owner.id {
				continue
			}
			hu := &intents[idx[hid]]
			ev := evOf[hid]
			srcRem := withoutI64(ev.Src, b.id)
			dstRem := withoutI64(ev.Dst, b.id)
			if sideBillSum(srcRem, billByID, hu.amt) < hu.amt-tol ||
				sideBillSum(dstRem, billByID, hu.amt) < hu.amt-tol {
				okAll = false
				break
			}
		}
		if !okAll {
			continue
		}
		for _, hid := range holders {
			if hid == owner.id {
				continue
			}
			ev := evOf[hid]
			ev.Src = withoutI64(ev.Src, b.id)
			ev.Dst = withoutI64(ev.Dst, b.id)
			evOf[hid] = ev
			dirty[hid] = true
		}
		o := &intents[idx[owner.id]]
		ev := evOf[owner.id]
		srcT, srcP, dstT, dstP, same := transitEvidenceTypes(*o)
		if same {
			if !containsI64(ev.Src, b.id) {
				ev.Src = append(ev.Src, b.id)
			}
			if !containsI64(ev.Dst, b.id) {
				ev.Dst = append(ev.Dst, b.id)
			}
		} else {
			if srcT != "" && billMatchesSide(b, transitSideSpec{srcT, srcP}) &&
				!containsI64(ev.Src, b.id) {
				ev.Src = append(ev.Src, b.id)
			}
			if dstT != "" && billMatchesSide(b, transitSideSpec{dstT, dstP}) &&
				!containsI64(ev.Dst, b.id) {
				ev.Dst = append(ev.Dst, b.id)
			}
		}
		evOf[owner.id] = ev
		dirty[owner.id] = true
	}
	if len(dirty) == 0 {
		return
	}
	for iid := range dirty {
		it := &intents[idx[iid]]
		oldEv := origEv[iid]
		newEv := evOf[iid]
		if idSetEq(oldEv.Src, newEv.Src) && idSetEq(oldEv.Dst, newEv.Dst) {
			continue
		}
		newSrc := reconcileTransitSettled(it.srcSettled, oldEv.Src,
			sideBillSum(newEv.Src, billByID, it.amt), billByID, it.amt)
		newDst := reconcileTransitSettled(it.dstSettled, oldEv.Dst,
			sideBillSum(newEv.Dst, billByID, it.amt), billByID, it.amt)
		var last *time.Time
		for _, id := range append(append([]int64{}, newEv.Src...), newEv.Dst...) {
			if bb, ok := billByID[id]; ok && (last == nil || bb.ts.After(*last)) {
				v := bb.ts
				last = &v
			}
		}
		if last == nil {
			last = it.lastEvidenceAt
		}
		blob, _ := json.Marshal(newEv)
		if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
			SET src_settled=$2,dst_settled=$3,evidence=$4,last_evidence_at=$5,updated_at=now()
			WHERE id=$1`, it.id, newSrc, newDst, blob, last); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit 仲裁证据写败 #%d: %v", it.id, err)
			continue
		}
		r.auditTransitReattr(ctx, *it, oldEv, newEv.Src, newEv.Dst,
			newSrc, newDst, it.state, map[string]any{"arb": "locked_yield"})
		log.Printf("[ledger] 在途 intent #%d 锁证仲裁归位 src=%.4f dst=%.4f（%d→%d 证）",
			it.id, newSrc, newDst, len(oldEv.Src)+len(oldEv.Dst), len(newEv.Src)+len(newEv.Dst))
	}
}

// rightfulTransitOwner rightful-owner 判据：bill.ts 落 intent 证据窗
// [initiated−2min,+24h] ∧ |bal_chg|≈amt（≤tol 精确类——部分额凭据
// 归属歧义不仲裁）∧ 任一侧 spec 匹配的候选中 initiated_at 最新者
// （并列取小 id）。nil=无主不仲裁。
func rightfulTransitOwner(b transitEvidenceRow, intents []transitIntent, tol float64) *transitIntent {
	var best *transitIntent
	for i := range intents {
		it := &intents[i]
		if math.Abs(math.Abs(b.balChg)-it.amt) > tol {
			continue
		}
		if b.ts.Before(it.initiatedAt.Add(-2*time.Minute)) ||
			b.ts.After(it.initiatedAt.Add(24*time.Hour)) {
			continue
		}
		srcT, srcP, dstT, dstP, _ := transitEvidenceTypes(*it)
		if srcT == "" {
			continue
		}
		if !billMatchesSide(b, transitSideSpec{srcT, srcP}) &&
			!billMatchesSide(b, transitSideSpec{dstT, dstP}) {
			continue
		}
		if best == nil || it.initiatedAt.After(best.initiatedAt) ||
			(it.initiatedAt.Equal(best.initiatedAt) && it.id < best.id) {
			best = it
		}
	}
	return best
}

// billMatchesSide bill 是否满足单侧凭据判据（type+符号方向）。
func billMatchesSide(b transitEvidenceRow, sp transitSideSpec) bool {
	if b.typ != sp.typ {
		return false
	}
	return !(sp.pos && b.balChg <= 0) && !(!sp.pos && b.balChg >= 0)
}

// sideBillSum 一侧 evidence 凭据额和（|bal_chg| 合计封顶 amt——
// 与 allocateTransitEvidence 返回值同口径）。
func sideBillSum(ids []int64, billByID map[int64]transitEvidenceRow, amt float64) float64 {
	sum := 0.0
	for _, id := range ids {
		if b, ok := billByID[id]; ok {
			sum += math.Abs(b.balChg)
		}
	}
	return math.Min(sum, amt)
}

// reconcileTransitSettled settled↔evidence 回冲：settled=非凭据残量
// （conservation 等来源）+当前 evidence 凭据和，封顶 amt。旧
// math.Max 残迹不再保——凭据被释后空证据侧归零而非留陈旧额
// （O-99997 #35 dst_settled≠0↔evidence 空集病灶根修）。
func reconcileTransitSettled(oldSettled float64, oldIDs []int64, venueNew float64,
	billByID map[int64]transitEvidenceRow, amt float64) float64 {
	nonVenue := oldSettled - sideBillSum(oldIDs, billByID, amt)
	if nonVenue < 0 {
		nonVenue = 0
	}
	return math.Min(amt, nonVenue+venueNew)
}
