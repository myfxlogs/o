package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"
)

// bucket_mirror_transit.go —— 在途逐笔 intent 闭环机件（O-53707 R4——
// 验收打回 sha=4dbf4869b：正侧预算覆盖=bounded corruption，trading
// 噪声被 earn 负侧消耗开预算误盖成账）。R4 根修形态（spec 钦定）：
//
//	①源侧临时抑制——孤立源户负差不写 fin_cashflow 腿，只开告警抑制
//	  （rs.suppressed——影响显形不改账）；目的侧到位时源差仍在账上，
//	  跨户零和守恒镜腿自然双腿落账；
//	②逐笔 intent 闭环——fin_risk_decision.id 为键（fin_transit_intent
//	  表，acct_transfer 永不复用作状态机）；op/venue/ccy/amt/src/dst/
//	  initiated_at/deadline/completion 全字段，旧 intent 缺 src/dst
//	  fail-closed 不登记；
//	③transit_stuck 重造——逐笔 intent 到期未结清升件（occurred_at
//	  业务龄口径钉死，禁 venue+ccy 净额互抵）；
//	④日志节流——守恒闸拒/抑制按 key+符号+金额带状态变更制。
//
// 行数闸拆分件——母件 bucket_mirror.go 守恒分解+镜像写径。

// transitOpWin 在途 op 窗表（spec②「按 Earn 现有语义优先考虑 15min
// 量级窗 redeemInFlightWin 同语义」——earn 族两 op 同窗；表外 op
// 零登记 fail-closed，DCD 链结算周期不同须真实证据另定窗=证不明
// 不启用覆盖）。
var transitOpWin = map[string]time.Duration{
	"earn_redeem":  15 * time.Minute,
	"earn_deposit": 15 * time.Minute,
}

// transitIntent 在途 intent 投影行（fin_transit_intent——逐笔键
// decision_id；src/dst_acct=登记时物化的 account_id 防读面漂移）。
type transitIntent struct {
	id             int64
	decisionID     int64
	op             string
	venue, ccy     string
	amt            float64
	srcAcct        string
	dstAcct        string
	initiatedAt    time.Time
	deadline       time.Time
	srcSettled     float64
	dstSettled     float64
	state          string
	evidence       []byte
	lastEvidenceAt *time.Time
}

// transitIntentBeat 在途 intent 生命周期拍上半（mirrorBucketTransfers
// 入口单源——登记新证+载开账 intent 供当拍匹配）。stuck 升件判在
// 腿写/结清收口之后跑（transitStuckCheck 尾拍——腿落账先于滞留判，
// 当拍到期边界的完成腿不误升）。
func (r *Runner) transitIntentBeat(ctx context.Context, accts []AccountRow) []transitIntent {
	r.registerTransitIntents(ctx, accts)
	open := r.openTransitIntents(ctx)
	r.settleTransitVenueEvidence(ctx, open, 0.01)
	return r.openTransitIntents(ctx)
}

// registerTransitIntents 新证登记：fin_risk_decision transfer 留痕行
// →fin_transit_intent（decision_id 幂等）。字段钉死：intent 须载
// op(窗表在册)/venue/ccy/amt>0/src/dst 子户名且解析到 distinct 活跃
// 账户——缺任一字段=旧 intent 形 fail-closed 不登记（spec②「缺方向/
// 账户/金额字段者不得参与覆盖」）。读败=本拍让位下拍重试（登记迟
// 滞窗=deadline 自然收缩，方向=少抑制多告警 fail-visible）。
func (r *Runner) registerTransitIntents(ctx context.Context, accts []AccountRow) {
	rows, err := r.pool.Query(ctx, `SELECT id, ts, intent FROM fin_risk_decision
		WHERE reason='transfer' AND decision='allow'
		AND ts > now() - interval '26 hours'
		AND NOT EXISTS (SELECT 1 FROM fin_transit_intent t
			WHERE t.decision_id = fin_risk_decision.id)`)
	if err != nil {
		r.rej.Inc("recon_probe_failed")
		log.Printf("WARN [ledger] 在途 intent 证据读败——本拍登记让位: %v", err)
		return
	}
	defer rows.Close()
	// 子户名→account_id 解析面（fin_account 活跃册——compAccount 同
	// 域；解析不出=该 intent fail-closed 跳过）。
	subAcct := map[string]map[string]string{} // venue→sub→account_id
	mirrorAcct := map[string]bool{}           // 镜像域账户集（okx 三桶）
	for _, a := range accts {
		if a.State != "active" {
			continue
		}
		if subAcct[a.Venue] == nil {
			subAcct[a.Venue] = map[string]string{}
		}
		subAcct[a.Venue][a.SubType] = a.ID
		if a.Venue == "okx" && (a.SubType == "earn" || a.SubType == "funding" || a.SubType == "trading") {
			mirrorAcct[a.ID] = true
		}
	}
	type cand struct {
		id     int64
		ts     time.Time
		op     string
		venue  string
		ccy    string
		amt    float64
		srcSub string
		dstSub string
	}
	var cands []cand
	for rows.Next() {
		var id int64
		var ts time.Time
		var raw []byte
		if err := rows.Scan(&id, &ts, &raw); err != nil {
			continue
		}
		var j struct {
			Op    string  `json:"op"`
			Venue string  `json:"venue"`
			Ccy   string  `json:"ccy"`
			Amt   float64 `json:"amt"`
			Src   string  `json:"src"`
			Dst   string  `json:"dst"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			continue
		}
		if _, ok := transitOpWin[j.Op]; !ok || j.Amt <= 0 ||
			j.Venue == "" || j.Ccy == "" || j.Src == "" || j.Dst == "" {
			continue // 表外 op/缺字段——fail-closed 不登记
		}
		srcID := subAcct[j.Venue][j.Src]
		dstID := subAcct[j.Venue][j.Dst]
		if srcID == "" || dstID == "" || srcID == dstID {
			continue // 账户解析不出/同户自转——fail-closed
		}
		if j.Venue != "okx" || j.Ccy != "USDT" || !mirrorAcct[srcID] || !mirrorAcct[dstID] {
			continue // 镜像域外 intent 不登记——覆盖面只吃 okx/USDT 三桶，
			// 域外登记=到期假 stuck 升件（fail-closed 不启用覆盖同律）
		}
		cands = append(cands, cand{id, ts, j.Op, j.Venue, j.Ccy, j.Amt, j.Src, j.Dst})
	}
	for _, c := range cands {
		win := transitOpWin[c.op]
		if _, err := r.pool.Exec(ctx, `INSERT INTO fin_transit_intent
			(decision_id,op,venue,ccy,amt,src_acct,dst_acct,initiated_at,deadline)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (decision_id) DO NOTHING`,
			c.id, c.op, c.venue, c.ccy, c.amt,
			subAcct[c.venue][c.srcSub], subAcct[c.venue][c.dstSub],
			c.ts, c.ts.Add(win)); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] 在途 intent 登记写败 decision=%d: %v", c.id, err)
			continue
		}
		log.Printf("[ledger] 在途 intent 登记 #%d op=%s %s/%s %.4f %s→%s（窗 %s）",
			c.id, c.op, c.venue, c.ccy, c.amt,
			subAcct[c.venue][c.srcSub], subAcct[c.venue][c.dstSub], win)
	}
}

// openTransitIntents 当前 open 集（登记后/结算后各拍重载——结算额
// 以库为准不吃内存态，重启零丢）。
func (r *Runner) openTransitIntents(ctx context.Context) []transitIntent {
	rows, err := r.pool.Query(ctx, `SELECT id,decision_id,op,venue,ccy,amt,
		src_acct,dst_acct,initiated_at,deadline,src_settled,dst_settled,state,evidence,last_evidence_at
		FROM fin_transit_intent WHERE state IN ('open','partial','stuck') ORDER BY initiated_at`)
	if err != nil {
		r.rej.Inc("recon_probe_failed")
		log.Printf("WARN [ledger] 在途 intent 开账读败——本拍按空集: %v", err)
		return nil
	}
	defer rows.Close()
	var out []transitIntent
	for rows.Next() {
		var it transitIntent
		if err := rows.Scan(&it.id, &it.decisionID, &it.op, &it.venue, &it.ccy, &it.amt,
			&it.srcAcct, &it.dstAcct, &it.initiatedAt, &it.deadline,
			&it.srcSettled, &it.dstSettled, &it.state, &it.evidence, &it.lastEvidenceAt); err != nil {
			continue
		}
		out = append(out, it)
	}
	return out
}

// transitCover 孤立差在途覆盖判（bucket_mirror.go 非守恒组逐成员
// 消费——两分支互斥）：
//
//	负差（delta<0）→源侧抑制：acct=某 open intent src_acct 且
//	  |delta|≤Σ该 intent src 余量+tol（全额可解释才抑——解释不全
//	  整组照告警 fail-visible）→rs.suppressed=true 零腿零升件；
//	正差（delta>0）→目的侧完成证据腿：acct=某 open intent dst_acct
//	  且该 intent src 已结清（≥amt−tol——源腿在账=链序约束）且
//	  |delta|≈其 dst 余量（±tol——精确额配对防噪声吸收，审计反证一
//	  +3 噪声形数学死亡）→写 acct_transfer 腿（transit=false 真完成
//	  腿）+dst_settled 归因；
//	余者→守恒闸拒日志径（节流面）留差走 ledger_diff。
//
// open 集=transitIntentBeat 载入（venue/ccy 已在 intent 行物化）。
func transitCover(open []transitIntent, acct, venue, ccy string,
	delta, tol float64, now time.Time) (suppressed bool, complete *transitIntent) {
	if delta < 0 {
		var cover float64
		for _, it := range open {
			if it.state != "stuck" && it.srcAcct == acct && it.venue == venue && it.ccy == ccy &&
				now.Before(it.deadline) {
				cover += it.amt - it.srcSettled
			}
		}
		if cover > 0 && math.Abs(delta) <= cover+tol {
			return true, nil
		}
		return false, nil
	}
	for i := range open {
		it := &open[i]
		if it.state == "stuck" || it.dstAcct != acct || it.venue != venue || it.ccy != ccy ||
			!now.Before(it.deadline) {
			continue
		}
		if it.srcSettled < it.amt-tol {
			continue // 源腿未在账——链序约束（dst 正差先到=无源证不盖）
		}
		need := it.amt - it.dstSettled
		if need <= tol {
			continue
		}
		if math.Abs(math.Abs(delta)-need) <= tol {
			return false, it
		}
	}
	return false, nil
}

// mirrorSigKey 守恒闸拒/抑制日志节流键（key+符号+金额带状态变更制——
// spec⑤「不得每秒刷同一形态」：同 key 同号同金额带=静默，变更/新现/
// 消解各落一行）。
func mirrorSigKey(kind, gkey, acct string, delta, tol float64) string {
	sign := 1
	if delta < 0 {
		sign = -1
	}
	bandW := math.Max(tol, 1.0)
	band := int64(math.Floor(math.Abs(delta) / bandW))
	return fmt.Sprintf("%s|%s|%s|%d|%d", kind, gkey, acct, sign, band)
}
