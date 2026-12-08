// tier_book.go —— O-70470 tier2 簿记面：已部署名义/在持 uly 统计
// （fin_strategy 伞行 template_ref='earn_tier2' 键域）+开仓成留痕
// （decision 量化字段+量表行）。与 tier.go 分件=check-lines 棘轮。
package earn

import (
	"context"
	"encoding/json"
	"log"
)

// tier2Committed 已部署 tier2 名义+在持 uly 集（伞策略 template_ref
// 键域 JOIN——id 不钉死值；state NOT IN 终态=在途/持仓全计入——
// 歧态势按已部署保守不双注）。
func (w *Worker) tier2Committed(ctx context.Context) (float64, map[string]bool, error) {
	rows, err := w.pool.Query(ctx, `SELECT e.inst_id, COALESCE(sum(e.notional_usd),0)
		FROM fin_execution e JOIN fin_strategy s ON s.id=e.strategy_ref
		WHERE s.template_ref=$1 AND e.state NOT IN ('closed','failed','rolled_back','rollback_failed')
		  AND EXISTS (SELECT 1 FROM md_dcd_product d WHERE d.product_id=e.inst_id)
		GROUP BY e.inst_id`, tier2StrategyTemplate)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var total float64
	instIDs := map[string]bool{}
	for rows.Next() {
		var id string
		var n float64
		if err := rows.Scan(&id, &n); err != nil {
			return 0, nil, err
		}
		total += n
		instIDs[id] = true
	}
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	uly := map[string]bool{}
	if len(instIDs) > 0 {
		ids := make([]string, 0, len(instIDs))
		for id := range instIDs {
			ids = append(ids, id)
		}
		urows, err := w.pool.Query(ctx, `SELECT DISTINCT ON (product_id) product_id, uly
			FROM md_dcd_product WHERE product_id = ANY($1) ORDER BY product_id, ts DESC`, ids)
		if err != nil {
			return 0, nil, err
		}
		defer urows.Close()
		for urows.Next() {
			var pid, u string
			if err := urows.Scan(&pid, &u); err != nil {
				return 0, nil, err
			}
			uly[u] = true
		}
		if err := urows.Err(); err != nil {
			return 0, nil, err
		}
	}
	return total, uly, nil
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
		"exec_id": execID, "strategy_ref": s.StrategyRef})
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen)
		VALUES($1,'allow','transfer',$2)`, intent, w.cfg.Generation()); err != nil {
		w.rej.Inc("write_err")
		log.Printf("ALERT [earn] tier2 decision 留痕写败（exec=%d）: %v", execID, err)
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
		"worst_loss_usd": s.WorstLoss, "term_days": s.TermDays})
	if _, err := w.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('配管','量表','earn_tier2',$1)`, note); err != nil {
		w.rej.Inc("write_err")
		log.Printf("ALERT [earn] tier2 量表写败（exec=%d）: %v", execID, err)
	}
	log.Printf("[earn] tier2 DCD 部署 exec=%d %s %.2f USDT apr=%.2f%% dist=%.1f%% strike=%.0f spot=%.0f",
		execID, s.ProductID, s.NotionalUSD, s.APR*100, s.DistPct*100, s.Strike, s.Spot)
}
