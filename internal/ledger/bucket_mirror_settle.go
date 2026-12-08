package ledger

import (
	"context"
	"fmt"
	"log"
	"math"
	"time"

	"o/internal/platform/escpost"
)

// bucket_mirror_settle.go —— 在途 intent 结清归因+滞留升件+闭环收口
// （O-53707 R4 拆分件——母件 bucket_mirror_transit.go 登记/载开/覆盖
// 判；本件=腿落账后的核销序、到期未结清逐笔升件、双侧结清闭环）。

// transitStuckCheck 逐笔 intent 到期未结清升件（R4③重造——禁
// venue+ccy 净额互抵/禁入库 ts 业务龄）：open intent 过 deadline 且
// 任一侧未结清（<amt−tol）→state=stuck+escalated 硬闸一次升件，
// note 携 intent id/decision_id/op/金额/源目的/deadline/已结清额/
// 缺失证据侧。escalated=true 后永不重升（新 intent=新 id=新事证）。
// 兼扫 legacy transit=true 腿：按 account_id 分组（禁跨户净额互抵）
// occurred_at 业务龄>24h 且 |Σ|>tol=滞留升件（R4 设计不再产新
// transit 腿——存量/外源腿只可能是异常残留，显式分组可追）。
func (r *Runner) transitStuckCheck(ctx context.Context, open []transitIntent, tol float64) {
	now := time.Now()
	for _, it := range open {
		if it.state != "open" && it.state != "partial" {
			continue
		}
		if now.Before(it.deadline) {
			continue
		}
		if it.state == "partial" {
			anchor := it.deadline
			if it.lastEvidenceAt != nil {
				anchor = *it.lastEvidenceAt
			}
			if now.Before(anchor.Add(2 * time.Hour)) {
				continue // venue 凭据部分到账仍在追余量——15min 不是赎回终态
			}
		}
		srcL := it.amt - it.srcSettled
		dstL := it.amt - it.dstSettled
		if srcL <= tol && dstL <= tol {
			continue // 双侧实质结清——闭环在 attribution 拍收
		}
		var miss string
		if srcL > tol && dstL > tol {
			miss = "源负差与目的正差双侧均无结清证据"
		} else if srcL > tol {
			miss = "源户负差未结清（守恒配对/完成腿未现）"
		} else {
			miss = "目的户正差未结清（钱未达终户）"
		}
		if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
			SET state='stuck', escalated=true, updated_at=now()
			WHERE id=$1 AND state='open'`, it.id); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] 在途 intent stuck 翻位写败 #%d: %v", it.id, err)
			continue
		}
		scope := fmt.Sprintf("transit_stuck_intent_%d", it.id)
		note := fmt.Sprintf("在途划转滞留升件 intent#%d decision#%d %s/%s %.4f %s→%s：发起 %s 截止 %s 已过，src结清 %.4f/%.4f dst结清 %.4f/%.4f——%s；定性归唤知会话",
			it.id, it.decisionID, it.venue, it.ccy, it.amt, it.srcAcct, it.dstAcct,
			it.initiatedAt.Format("01-02 15:04"), it.deadline.Format("01-02 15:04"),
			it.srcSettled, it.amt, it.dstSettled, it.amt, miss)
		if _, err := escpost.Insert(ctx, r.pool, "对账", scope, note, 24*time.Hour); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit_stuck 升件写败 %s: %v", scope, err)
		}
		log.Printf("[ledger] 在途 intent #%d 到期未结清升件（%s）", it.id, miss)
	}
	// legacy transit 腿按账户分组滞留（禁净额互抵——+30/-30 异户
	// 独立滞留互不掩盖；occurred_at 业务龄，入库 ts 不作龄）。
	rows, err := r.pool.Query(ctx, `SELECT account_id, venue, ccy,
		sum(amount), count(*), min(occurred_at)
		FROM fin_cashflow WHERE kind='acct_transfer' AND transit
		GROUP BY account_id, venue, ccy`)
	if err != nil {
		r.rej.Inc("recon_probe_failed")
		log.Printf("WARN [ledger] 在途滞留探测读败: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var acct, venue, ccy string
		var sum float64
		var n int
		var oldest time.Time
		if err := rows.Scan(&acct, &venue, &ccy, &sum, &n, &oldest); err != nil {
			continue
		}
		if math.Abs(sum) <= tol || now.Sub(oldest) <= 24*time.Hour {
			continue
		}
		scope := fmt.Sprintf("transit_stuck_legacy_%s_%s", acct, ccy)
		note := fmt.Sprintf("在途结算滞留升件 %s/%s acct=%s：transit 腿 %d 笔净额 %.4f 超容差 %.2f，最老腿业务龄 %s 过 24h——显式标记腿滞留实锤，定性归唤知会话",
			venue, ccy, acct, n, sum, tol, oldest.Format("01-02 15:04"))
		if _, err := escpost.Insert(ctx, r.pool, "对账", scope, note, 24*time.Hour); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit_stuck 升件写败 %s: %v", scope, err)
		}
	}
}

// settleTransitLeg 守恒配对腿落账后的 intent 归因（bucket_mirror.go
// 腿写径同源调用——acct+符号+额对 open intent 逐笔核销，禁 op/账户
// 聚合互借：src 负腿只核 src_acct、dst 正腿只核 dst_acct，旧 intent
// 先核各 cap 自己 amt）。dst 侧带链序约束（srcSettled≥amt−tol 才核——
// 钱未离源证不先记到达，防 dst 噪声腿给未走完链的 intent 充数）；
// 单腿金额在 open intent 间分配（先到先得 cap 各自余量——一腿不得
// 全额重复记入多 intent：并发同向两笔 40 的腿=-40 只核销一笔的
// src 侧，spec③「不得互借额度」硬约束）。调用序=负腿先行（两相位——
// 同拍 src/dst 腿齐落时 dst 见已更新 srcSettled）。
func (r *Runner) settleTransitLeg(ctx context.Context, open []transitIntent,
	acct string, amount float64, legRef int64, tol float64) {
	if amount == 0 {
		return
	}
	col := ""
	if amount < 0 {
		col = "src_settled"
	} else {
		col = "dst_settled"
	}
	remaining := math.Abs(amount)
	for i := range open {
		if remaining <= 1e-9 {
			break
		}
		it := &open[i]
		if it.state == "stuck" {
			continue // stuck 不吃守恒腿——UPDATE 态闸虽兜底，但 remaining
			// 已被吞=腿预算空耗，后续 open intent 领不满（错配防线）
		}
		match := false
		if amount < 0 && it.srcAcct == acct {
			match = true
		} else if amount > 0 && it.dstAcct == acct {
			match = true
		}
		if !match {
			continue
		}
		done := it.srcSettled
		if amount > 0 {
			done = it.dstSettled
			// 链序约束：dst 结清须 src 腿已在账（未离源的到达=证据
			// 不全不核销——同拍两相位保证 src 负腿先结）。
			if it.srcSettled < it.amt-tol {
				continue
			}
		}
		need := it.amt - done
		if need <= 0 {
			continue
		}
		use := math.Min(remaining, need)
		if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
			SET `+col+`=`+col+`+$2,state='partial',last_evidence_at=now(),updated_at=now()
			WHERE id=$1 AND state IN ('open','partial')`,
			it.id, use); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] 在途 intent 结清归因写败 #%d: %v", it.id, err)
			continue
		}
		remaining -= use
		if amount < 0 {
			it.srcSettled += use
		} else {
			it.dstSettled += use
		}
		log.Printf("[ledger] 在途 intent #%d %s 结清 +%.4f（累计 %.4f/%.4f leg_ref=%d）",
			it.id, map[bool]string{true: "src", false: "dst"}[amount < 0],
			use, it.srcSettled, it.dstSettled, legRef)
	}
}

// settleTransitLegID 完成腿定点结清（transitCover 已验 srcSettled
// 链序+额精确配对的目的侧腿——直接核销指定 intent 不走分配序，
// 并发同向多 intent 时完成证据不错付给先到者）。链序复核防御
// （cover 判后 src 侧若被并发改动=不核销 fail-visible）。
func (r *Runner) settleTransitLegID(ctx context.Context, it *transitIntent,
	amount float64, legRef int64, tol float64) {
	if amount <= 0 {
		return // 完成腿恒正——负额走不到此径
	}
	if it.srcSettled < it.amt-tol {
		log.Printf("WARN [ledger] 在途 intent #%d 完成腿链序复核败（src结清 %.4f<%.4f）——不核销",
			it.id, it.srcSettled, it.amt-tol)
		return
	}
	use := math.Min(amount, it.amt-it.dstSettled)
	if use <= 0 {
		return
	}
	if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
		SET dst_settled=dst_settled+$2,state='partial',last_evidence_at=now(),updated_at=now()
		WHERE id=$1 AND state IN ('open','partial')`,
		it.id, use); err != nil {
		r.rej.Inc("write_err")
		log.Printf("WARN [ledger] 在途 intent 定点结清写败 #%d: %v", it.id, err)
		return
	}
	it.dstSettled += use
	log.Printf("[ledger] 在途 intent #%d dst 定点结清 +%.4f（累计 %.4f/%.4f leg_ref=%d）",
		it.id, use, it.srcSettled, it.dstSettled, legRef)
}

// closeTransitIntents 双侧结清闭环收口（每拍尾段——src/dst 各
// ≥amt−tol=closed 终态+completion_ref 证据锚）。
func (r *Runner) closeTransitIntents(ctx context.Context, tol float64) {
	if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent
		SET state='closed', completion_ref=CASE WHEN evidence<>'{}'::jsonb THEN 'venue_bill_evidence' ELSE 'conservation_pair' END, updated_at=now()
		WHERE state IN ('open','partial','stuck')
		AND src_settled >= amt - $1 AND dst_settled >= amt - $1`, tol); err != nil {
		r.rej.Inc("write_err")
		log.Printf("WARN [ledger] 在途 intent 闭环收口写败: %v", err)
	}
}
