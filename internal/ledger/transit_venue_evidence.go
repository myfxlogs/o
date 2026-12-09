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

// settleTransitVenueEvidence 按 fin_venue_bill 追 open/partial/stuck 未闭环
// intent 的源/目的侧凭据。stuck 也参与补证——若原 stuck 是净额互抵假账，
// 双侧凭据齐后 closeTransitIntents 仍可闭环；escalated 历史行不删除。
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
	if oldest.IsZero() {
		return // 全员超龄 stuck——窗内零凭据可补，跳过扫描
	}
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
	var bills []transitEvidenceRow
	for rows.Next() {
		var b transitEvidenceRow
		if err := rows.Scan(&b.id, &b.billID, &b.ts, &b.typ, &b.balChg); err == nil {
			bills = append(bills, b)
		}
	}
	if len(bills) == 0 {
		return
	}
	used := map[int64]bool{}
	ownEv := map[int64]transitEvidenceSet{}
	evRows, err := r.pool.Query(ctx, `SELECT id,evidence FROM fin_transit_intent WHERE evidence<>'{}'::jsonb`)
	if err == nil {
		for evRows.Next() {
			var iid int64
			var raw []byte
			var ev transitEvidenceSet
			if err := evRows.Scan(&iid, &raw); err == nil && json.Unmarshal(raw, &ev) == nil {
				ownEv[iid] = ev
				for _, id := range append(append([]int64{}, ev.Src...), ev.Dst...) {
					used[id] = true
				}
			}
		}
		evRows.Close()
	}
	for i := range intents {
		it := &intents[i]
		if it.state == "stuck" && time.Since(it.initiatedAt) > stuckEvidenceHorizon {
			continue // 超龄 stuck 不参证——防其以新窗 bill 顶名闭环
		}
		srcType, srcPos, dstType, dstPos, same := transitEvidenceTypes(*it)
		if srcType == "" {
			continue
		}
		ev := ownEv[it.id]
		srcSum, srcIDs, srcLast := allocateTransitEvidence(*it, bills, used, ev.Src, srcType, srcPos, it.amt, tol)
		dstSum, dstIDs, dstLast := allocateTransitEvidence(*it, bills, used, ev.Dst, dstType, dstPos, it.amt, tol)
		if same {
			// funding→earn 申购 type75 一账同证源/目的两侧：同 bill 可双归，
			// 但跨 intent 仍不得复用。
			for _, id := range srcIDs {
				if !containsI64(dstIDs, id) {
					dstIDs = append(dstIDs, id)
				}
			}
			dstSum = math.Max(dstSum, srcSum)
			if dstLast == nil || (srcLast != nil && srcLast.After(*dstLast)) {
				dstLast = srcLast
			}
		}
		if len(srcIDs) == len(ev.Src) && len(dstIDs) == len(ev.Dst) {
			continue // 无新凭据
		}
		newSrc := math.Max(it.srcSettled, srcSum)
		newDst := math.Max(it.dstSettled, dstSum)
		state := it.state
		if state == "open" || state == "partial" {
			state = "open"
			if newSrc > tol || newDst > tol {
				state = "partial"
			}
		}
		last := it.lastEvidenceAt
		for _, cand := range []*time.Time{srcLast, dstLast} {
			if cand != nil && (last == nil || cand.After(*last)) {
				v := *cand
				last = &v
			}
		}
		blob, _ := json.Marshal(transitEvidenceSet{Src: srcIDs, Dst: dstIDs})
		if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
			SET src_settled=$2,dst_settled=$3,state=$4,evidence=$5,last_evidence_at=$6,updated_at=now()
			WHERE id=$1`, it.id, newSrc, newDst, state, blob, last); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit venue 凭据归因写败 #%d: %v", it.id, err)
			continue
		}
		it.srcSettled, it.dstSettled, it.state, it.evidence, it.lastEvidenceAt = newSrc, newDst, state, blob, last
		log.Printf("[ledger] 在途 intent #%d venue凭据结清 src=%.4f dst=%.4f state=%s", it.id, newSrc, newDst, state)
	}
}

// transitEvidenceTypes op→源/目的侧 venue bill type+符号判据。OKX
// funding 账单 bal_chg 恒为 funding 户视角：76=Simple Earn redemption
// 正额（earn→funding）；131=Transferred to trading 负额（funding→
// trading）；130=Received from trading 正额；75=Simple Earn
// subscription 负额（funding→earn）。src 侧凭据=证明源户付出的那笔
// bill——常规径源付出在 funding 视角呈正额（对家到账），唯 funding
// 直购 earn 时源= funding 自身付出=75 负额，srcPos 须随 same 翻负；
// same=funding 直购时 75 一账同证源/目的两侧（dst 侧同 bill 镜像）。
func transitEvidenceTypes(it transitIntent) (srcType string, srcPos bool, dstType string, dstPos bool, same bool) {
	if it.op == "earn_redeem" {
		return "76", true, "131", false, false
	}
	if it.op != "earn_deposit" {
		return "", false, "", false, false
	}
	if it.srcAcct == "okx:funding" {
		return "75", false, "75", false, true
	}
	return "130", true, "75", false, false
}

// allocateTransitEvidence 从未消费 bill 中按时序认领一侧凭据。金额不得
// 明显超余量（利息/尘埃容差 0.5 内允许，超额行宁缺毋滥防噪声吞并）。
// 凭据时窗双界：下界=发起前 2min（登记滞后容差），上界=发起+24h——
// earn 赎回/划转异步到账以小时计，24h 外的同型 bill 属新一轮事件；
// 无上界时最老 intent 会向未来越界抢新 intent 的 bill 顶名闭环
// （stuck 复活径与在途 intent 的错配防线）。
func allocateTransitEvidence(it transitIntent, bills []transitEvidenceRow, used map[int64]bool,
	prior []int64, typ string, positive bool, amt, tol float64) (float64, []int64, *time.Time) {
	ids := append([]int64{}, prior...)
	seen := map[int64]bool{}
	var sum float64
	for _, id := range prior {
		seen[id] = true
		for _, b := range bills {
			if b.id == id {
				sum += math.Abs(b.balChg)
			}
		}
	}
	if sum > amt {
		sum = amt
	}
	var last *time.Time
	for _, b := range bills {
		if b.typ != typ || seen[b.id] || used[b.id] ||
			b.ts.Before(it.initiatedAt.Add(-2*time.Minute)) ||
			b.ts.After(it.initiatedAt.Add(24*time.Hour)) {
			continue
		}
		if positive && b.balChg <= 0 || !positive && b.balChg >= 0 {
			continue
		}
		need := amt - sum
		if need <= tol {
			break
		}
		abs := math.Abs(b.balChg)
		if abs > need+0.5 {
			continue
		}
		use := math.Min(abs, need)
		sum += use
		ids = append(ids, b.id)
		seen[b.id] = true
		used[b.id] = true
		v := b.ts
		if last == nil || v.After(*last) {
			last = &v
		}
	}
	return math.Min(sum, amt), ids, last
}

func containsI64(xs []int64, x int64) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
