// gridsnap.go —— O-68900 网格bot读面快照细胞：venue-native bot 的
// 「3张网格跌出区间怎么办」仪表盘缺口根修——执行环 snapSync 同拍距
// （okxgrid.snap_sec 实读）同数据面（Details 全字段）顺挂 fin_grid_snap
// 落账+出/回区间态变观测行（escpost.Observe 观测档——不挤待决，
// O-60830 火力纪律）。非目标：网格调参/自动处置（读面先行另票）。
package okxgrid

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"o/internal/platform/escpost"
)

// gridSnapVals fin_grid_snap 解析列（口径注记：
//
//	mark_px=Details.RunPx（skewobserve 库存估值同用价=venue 回报运行价）；
//	inv_cost=investment−cur_quote_sz=quote 计价库存成本（投入中仍以
//	quote 形躺账的部分=未转基币段；转基币段成本=inv−cur_quote）；
//	out_of_range 仅判据齐（minPx>0∧maxPx>minPx∧runPx>0）才置位——
//	判据缺=不可判不虚构（列注见迁移，消费面查 run_px NULL 自知）。
type gridSnapVals struct {
	minPx, maxPx, runPx              float64
	investment, curBase, curQuote    float64
	invCost, gridProfit, floatProfit float64
	totalPnl                         float64
	outOfRange, oorKnown             bool
}

func gridSnapCalc(d *Details) gridSnapVals {
	v := gridSnapVals{
		minPx: parseF(d.MinPx), maxPx: parseF(d.MaxPx), runPx: parseF(d.RunPx),
		investment: parseF(d.Investment), curBase: parseF(d.CurBaseSz),
		curQuote:   parseF(d.CurQuoteSz),
		gridProfit: parseF(d.GridProfit), floatProfit: parseF(d.FloatProfit),
		totalPnl: parseF(d.TotalPnl),
	}
	v.invCost = v.investment - v.curQuote
	if v.investment < 0 {
		v.invCost = 0
	}
	v.oorKnown = v.minPx > 0 && v.maxPx > v.minPx && v.runPx > 0
	v.outOfRange = v.oorKnown && (v.runPx < v.minPx || v.runPx > v.maxPx)
	return v
}

// gridSnap 一拍一 bot——fin_grid_snap 落行+出/回区间态变 escpost 观测。
// 旁路语义同 skewObserve：读败/写败记日志不阻 snapSync 主径。
func (r *Runner) gridSnap(ctx context.Context, botID int64, d *Details) {
	v := gridSnapCalc(d)
	raw, _ := json.Marshal(d)
	// 态变检测须先读上拍行——insert 后 prev 即本行（幂等跨重启读账续判）。
	// 首拍无前行/读败=prev 保 nil 不误判（观测档旁路不阻主径）。
	var prev *bool
	_ = r.pool.QueryRow(ctx,
		`SELECT out_of_range FROM fin_grid_snap WHERE algo_id=$1
		 ORDER BY id DESC LIMIT 1`, d.AlgoID).Scan(&prev)
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_grid_snap
		(bot_id,algo_id,inst_id,state,min_px,max_px,run_px,investment,
		 cur_base_sz,cur_quote_sz,inv_cost,grid_profit,float_profit,
		 total_pnl,out_of_range,details)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		botID, d.AlgoID, d.InstID, d.State,
		numOrNil(v.minPx), numOrNil(v.maxPx), numOrNil(v.runPx),
		numOrNil(v.investment), numOrNil(v.curBase), numOrNil(v.curQuote),
		numOrNil(v.invCost), numOrNil(v.gridProfit), numOrNil(v.floatProfit),
		numOrNil(v.totalPnl), v.outOfRange, raw); err != nil {
		log.Printf("[okxgrid] bot %s grid_snap 落账败: %v", d.AlgoID, err)
		return
	}
	if !v.oorKnown {
		return // 判据缺不度量不告警（fail-closed 不虚构区间态）
	}
	switch {
	case prev == nil && v.outOfRange:
		r.gridOorObserve(ctx, d, v, "首见即出区间")
	case prev != nil && *prev != v.outOfRange:
		if v.outOfRange {
			r.gridOorObserve(ctx, d, v, "出区间")
		} else {
			r.gridOorObserve(ctx, d, v, "回区间")
		}
	}
}

// gridOorObserve 出/回区间观测行（观测档——venue bot 跌出区间=网格收益
// 停+纯裸多暴露，本票立项直接病因；观测不挤待决，处置另票）。
func (r *Runner) gridOorObserve(ctx context.Context, d *Details, v gridSnapVals, what string) {
	note := fmt.Sprintf("bot algo=%s inst=%s %s run_px=%.6g 区间[%.6g,%.6g] inv=%.2f 库存=%.4f 成本=%.2f 浮盈=%.2f——网格停收益/裸多暴露",
		d.AlgoID, d.InstID, what, v.runPx, v.minPx, v.maxPx,
		v.investment, v.curBase, v.invCost, v.floatProfit)
	if _, err := escpost.Observe(ctx, r.pool, "网格", "okxgrid_oor_"+d.InstID, note); err != nil {
		log.Printf("[okxgrid] oor 观测写败: %v", err)
	}
}

// gridSyncState fin_bot_order 末态同步（自 run.go snapSync 拆出——
// check-lines 300 棘轮：venue 态 stopped/stopping→实体账迁 stopped+
// 末详情回填；launched→stopped 首迁触发 bot 停观测行，态变天然去重）。
func (r *Runner) gridSyncState(ctx context.Context, botID int64, d *Details, raw []byte) error {
	st := d.State
	if st == "stopped" || st == "stopping" {
		st = "stopped"
		if _, err := r.pool.Exec(ctx,
			`UPDATE fin_bot_order SET state=$2,stopped_at=COALESCE(stopped_at,now()),
			 last_details=$3,last_synced_at=now() WHERE id=$1 AND state='launched'`,
			botID, st, raw); err != nil {
			return err
		}
		r.gridStopObserve(ctx, d)
		return nil
	}
	_, err := r.pool.Exec(ctx,
		`UPDATE fin_bot_order SET last_details=$2,last_synced_at=now() WHERE id=$1`,
		botID, raw)
	return err
}

// gridStopObserve bot 停=关键态变观测行（观测档不挤待决；launched→
// stopped 首迁触发一次——下拍该 bot 出查询集，态变天然去重）。
func (r *Runner) gridStopObserve(ctx context.Context, d *Details) {
	note := fmt.Sprintf("bot algo=%s inst=%s venue 态=%s 停——快照账 fin_grid_snap 末行在案", d.AlgoID, d.InstID, d.State)
	if _, err := escpost.Observe(ctx, r.pool, "网格", "okxgrid_bot_stop", note); err != nil {
		log.Printf("[okxgrid] bot 停观测写败: %v", err)
	}
}

// numOrNil 零值落 NULL——不可判字段不落 0.0 假值（0 与缺判同形混淆防）。
func numOrNil(f float64) any {
	if f == 0 {
		return nil
	}
	return f
}
