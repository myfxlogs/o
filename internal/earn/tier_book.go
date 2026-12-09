// tier_book.go —— O-70470 tier2 簿记面：已部署名义/在持 uly 统计
// （fin_strategy 伞行 template_ref='earn_tier2' 键域）+开仓成留痕
// （decision 量化字段+量表行）。与 tier.go 分件=check-lines 棘轮。
package earn

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
)

// tier2CommittedBook 伞策略下已部署名义/uly 按锁仓币分类桶
// （O-70630 币种分桶——USDT 臂只计 USD 稳定币锁仓名义、BTC 臂只计
// BTC 锁仓名义；他 crypto 锁仓归 Other 双边保守计入——名义额皆
// USD 计价可比，混计=跨臂挤占 headroom 假账根修）。
type tier2CommittedBook struct {
	USD   float64 // USD 稳定币锁仓已部署名义合计
	BTC   float64 // BTC 锁仓已部署名义合计（USD 计）
	Other float64 // 其他 crypto 锁仓名义合计（USD 计）
	// uly 集合同分桶——跨臂同 uly 不互斥由调用侧并集裁（BTC-C 与
	// USDT-P 同 underlying=不同押品形并存属正常 collar 结构；臂内
	// 同 uly 不叠律不变）。
	UlyUSD, UlyBTC, UlyOther map[string]bool
}

// tier2Committed 已部署 tier2 名义+在持 uly 集（伞策略 template_ref
// 键域 JOIN——id 不钉死值；state NOT IN 终态=在途/持仓全计入——
// 歧态势按已部署保守不双注）。O-70630：返回值币种分桶（原单值
// total=全锁仓币混合——BTC 臂部署后 USDT 臂 headroom 被跨币挤占
// 假账）。
func (w *Worker) tier2Committed(ctx context.Context) (tier2CommittedBook, error) {
	var book tier2CommittedBook
	book.UlyUSD, book.UlyBTC, book.UlyOther = map[string]bool{}, map[string]bool{}, map[string]bool{}
	rows, err := w.pool.Query(ctx, `SELECT e.inst_id, COALESCE(sum(e.notional_usd),0)
		FROM fin_execution e JOIN fin_strategy s ON s.id=e.strategy_ref
		WHERE s.template_ref=$1 AND e.state NOT IN ('closed','failed','rolled_back','rollback_failed')
		  AND EXISTS (SELECT 1 FROM md_dcd_product d WHERE d.product_id=e.inst_id)
		GROUP BY e.inst_id`, tier2StrategyTemplate)
	if err != nil {
		return book, err
	}
	defer rows.Close()
	instN := map[string]float64{}
	for rows.Next() {
		var id string
		var n float64
		if err := rows.Scan(&id, &n); err != nil {
			return book, err
		}
		instN[id] = n
	}
	if err := rows.Err(); err != nil {
		return book, err
	}
	if len(instN) == 0 {
		return book, nil
	}
	ids := make([]string, 0, len(instN))
	for id := range instN {
		ids = append(ids, id)
	}
	urows, err := w.pool.Query(ctx, `SELECT DISTINCT ON (product_id) product_id, uly,
		COALESCE(raw->>'notionalCcy','')
		FROM md_dcd_product WHERE product_id = ANY($1) ORDER BY product_id, ts DESC`, ids)
	if err != nil {
		return book, err
	}
	defer urows.Close()
	for urows.Next() {
		var pid, u, lockCcy string
		if err := urows.Scan(&pid, &u, &lockCcy); err != nil {
			return book, err
		}
		switch {
		case lockCcy == btcLockCcy:
			book.BTC += instN[pid]
			book.UlyBTC[u] = true
		case usdStableLockCcy(lockCcy):
			book.USD += instN[pid]
			book.UlyUSD[u] = true
		default: // 锁仓币缺位/他 crypto——保守双边计（不臆归类）
			book.Other += instN[pid]
			book.UlyOther[u] = true
		}
	}
	if err := urows.Err(); err != nil {
		return book, err
	}
	return book, nil
}

// tier2Book 开仓成留痕：decision 行（量化字段全载——接盘成本/安全边际/
// 本金界=风险环可裁面证据）+ops_event 量表（预期年化改善=notional×
// (apr−活期率)/365 日额——spec 验收「改善量化入 ops_event 簿记」）。
func (w *Worker) tier2Book(ctx context.Context, s Tier2Spec, execID int64) {
	intent, _ := json.Marshal(map[string]any{
		"kind": "earn_tier2", "op": "dcd_open", "venue": w.venue, "ccy": w.ccy,
		"product_id": s.ProductID, "uly": s.Uly, "direction": s.Direction,
		"notional_usd": s.NotionalUSD, "strike": s.Strike, "spot": s.Spot,
		"apr": s.APR, "term_days": s.TermDays, "dist_pct": s.DistPct,
		"assign_cost_usd_per_btc": s.Strike, "worst_loss_usd": s.WorstLoss,
		// O-70630 币本位载荷（BTC 臂实证锚——空值=USDT 旧径无害）：
		// notional_ccy/amt=锁仓币+数量（btc_amount 泊行对账锚）、
		// notional_sz=venue 名义串、anchor_px=守锚裁定值（锚守实证）。
		"notional_ccy": s.NotionalCcy, "notional_amt": s.NotionalAmt,
		"notional_sz": s.NotionalSz, "anchor_px": s.AnchorPx,
		"exec_id": execID, "strategy_ref": s.StrategyRef})
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen)
		VALUES($1,'allow','transfer',$2)`, intent, w.cfg.Generation()); err != nil {
		w.rej.Inc("write_err")
		log.Printf("ALERT [earn] tier2 decision 留痕写败（exec=%d）: %v", execID, err)
		w.tier2BookEsc(ctx, execID, "decision", err)
	}
	// 预期年化改善量化：tier2 APR−活期基准（md_earn_rate 现货率同源）。
	var earnRate float64
	_ = w.pool.QueryRow(ctx, `SELECT rate FROM md_earn_rate WHERE venue=$1 AND ccy=$2`, w.venue, w.ccy).Scan(&earnRate)
	daily := s.NotionalUSD * (s.APR - earnRate) / 365
	note, _ := json.Marshal(map[string]any{
		"exec_id": execID, "product": s.ProductID, "uly": s.Uly,
		"notional_usd": s.NotionalUSD, "apr": s.APR, "earn_rate": earnRate,
		"est_daily_gain_usd": daily, "est_annual_gain_usd": daily * 365,
		"strike": s.Strike, "spot": s.Spot, "dist_pct": s.DistPct,
		"worst_loss_usd": s.WorstLoss, "term_days": s.TermDays,
		// O-70630：BTC 臂泊行 btc_amount=锁仓币数量（venue 对账锚）+
		// 锚守实证载荷（anchor_px/strike≥anchor 判据值）。
		"notional_ccy": s.NotionalCcy, "btc_amount": s.NotionalAmt,
		"notional_sz": s.NotionalSz, "anchor_px": s.AnchorPx})
	if _, err := w.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('配管','量表','earn_tier2',$1)`, note); err != nil {
		w.rej.Inc("write_err")
		log.Printf("ALERT [earn] tier2 量表写败（exec=%d）: %v", execID, err)
		w.tier2BookEsc(ctx, execID, "量表", err)
	}
	ccy := s.NotionalCcy
	if ccy == "" {
		ccy = "USDT"
	}
	log.Printf("[earn] tier2 DCD 部署 exec=%d %s %.2f %s apr=%.2f%% dist=%.1f%% strike=%.0f spot=%.0f",
		execID, s.ProductID, s.NotionalUSD, ccy, s.APR*100, s.DistPct*100, s.Strike, s.Spot)
}

// tier2BookEsc tier2Book 写败 durable 升件（O-71170——原径仅
// log.Printf=重启即蒸发静默零行；24h 同 exec+面去重，升件写败再
// log 兜底不连坐）。
func (w *Worker) tier2BookEsc(ctx context.Context, execID int64, what string, werr error) {
	scope := fmt.Sprintf("exec:%d:%s", execID, what)
	var dup bool
	if err := w.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ops_event
		WHERE event='升件' AND esc_class='tier2_book_fail' AND esc_scope=$1
		AND ts>now()-interval '24 hours')`, scope).Scan(&dup); err != nil || dup {
		return
	}
	note := fmt.Sprintf("tier2Book %s 留痕写败 exec=%d: %v——开仓已成但量化证据缺行（历史缺口如实标 absent 不补伪 decision）", what, execID, werr)
	if _, err := w.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('配管','升件','',$1,'tier2_book_fail',$2)`, note, scope); err != nil {
		log.Printf("ALERT [earn] tier2_book_fail 升件写败 exec=%d: %v", execID, err)
	}
}

// tier2BookGapAudit tier2Book 静默零行兜底审计（O-71170——生产三仓
// 实证：dcdexec.Open 败径 return 先于 tier2Book 调用=留痕环断零行；
// O-70670 INITIAL 态映射根修后新径已通，本件兜未来任何静默缺口）。
// 伞下 exec 非失败态∧无对应 dcd_open decision 留痕=缺口集→升件
// （esc_scope=缺口 exec id 集——集变即新告警，集同 24h 去重；
// 历史缺口如实标 absent 不补伪行）。
func (w *Worker) tier2BookGapAudit(ctx context.Context) {
	rows, err := w.pool.Query(ctx, `SELECT e.id FROM fin_execution e
		JOIN fin_strategy s ON s.id=e.strategy_ref
		WHERE s.template_ref=$1
		  AND e.state NOT IN ('failed','rolled_back','rollback_failed')
		  AND NOT EXISTS (SELECT 1 FROM fin_risk_decision r
			WHERE r.intent->>'kind'='earn_tier2' AND r.intent->>'op'='dcd_open'
			  AND r.intent->>'exec_id'=e.id::text)
		ORDER BY e.id`, tier2StrategyTemplate)
	if err != nil {
		log.Printf("[earn] tier2BookGapAudit 查败: %v", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprint(id)
	}
	scope := strings.Join(parts, ",")
	var dup bool
	if err := w.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ops_event
		WHERE event='升件' AND esc_class='tier2_book_gap' AND esc_scope=$1
		AND ts>now()-interval '24 hours')`, scope).Scan(&dup); err != nil || dup {
		return
	}
	note := fmt.Sprintf("tier2Book 静默零行缺口 exec=%s——开仓 exec 非失败态但无 dcd_open 量化留痕（生产三仓根因=Open 败径先于 book 调用，O-70670 已修；历史缺口如实标 absent 不补伪 decision）", scope)
	if _, err := w.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('配管','升件','',$1,'tier2_book_gap',$2)`, note, scope); err != nil {
		log.Printf("ALERT [earn] tier2_book_gap 升件写败: %v", err)
	}
}
