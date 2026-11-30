// oppsurface.go —— 泛化机会面扫描臂（O-49732）：五面统一折
// net_apr 排序行集落 ops_event 量表（纯观测面——零处置零提案写径，
// 方向裁量归下游会话/决策链）。
//
//	面① funding   md_funding 最新行/inst——|rate|×8760/周期年化
//	面② earn      md_earn_rate——活期率直读（垫底基准项）
//	面③ dcd       md_dcd_product 在架 USDT 品——dcd.ScreenYield 双条件
//	              菜单判同源单点（判据零漂移——yieldGate 抽公共闸）
//	面④ spread    md_ticks 跨所 canon 配对——可执行盘口边（非中间价差）
//	面⑤ hypothesis fin_opp_hypothesis 未决卡——率不可算 unevaluable
//
// 排序=net_apr 降序→capacity 降序→evidence_ref 定序；unevaluable 沉底
// （率/价缺位不臆造分 fail-closed）。读面=md 池（SG_PG_DSN），写面=
// fin 池 ops_event（fin 域——md 池无面，同 regime/ctx 先例）。
package oppsurface

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
	"o/internal/platform/roster"
	"o/internal/research/armwatch"
)

// Runner 机会面扫描臂（周期拍——机会面无推送事件源，D-0008-B 慢拍
// 轮询唯一径；sched-exempt-ok 同 gapscan 先例）。
type Runner struct {
	pool  *pgxpool.Pool // md 域——md_* 读面
	fin   *pgxpool.Pool // fin 域——ops_event 写+fin_opp_hypothesis 读
	cfg   *config.Client
	rej   *rejects.Door
	watch *armwatch.Watch
}

func NewRunner(pool *pgxpool.Pool, cfg *config.Client) *Runner {
	return &Runner{pool: pool, cfg: cfg, watch: armwatch.New("机会面扫描"),
		rej: rejects.New("research", "oppsurface_emit_err", "oppsurface_fin_missing")}
}

// AttachFin 挂 fin 正本池（ops_event 写径+fin_opp_hypothesis 读面；
// nil=写径缺显形不静默——面照产行集但落行缺席 WARN）。
func (r *Runner) AttachFin(pool *pgxpool.Pool) *Runner { r.fin = pool; return r }

// AttachAlerter 挂业主告警通道（臂静默——T-0117 返修先例）。
func (r *Runner) AttachAlerter(a *notify.Alerter) *Runner { r.watch.AttachAlerter(a); return r }

// Run 在编岗+周期扫描（注册+心跳 30s+拍距热启 research.oppsurface.
// interval_min 缺省 60min——首拍即扫）。
func (r *Runner) Run(ctx context.Context, errc chan<- error) {
	if err := roster.Register(ctx, r.pool, "机会面扫描", "research",
		"泛化机会面——funding/earn/DCD/价差/假想卡五面折 net_apr 统一尺排序量表", nil); err != nil {
		errc <- fmt.Errorf("机会面扫描 register: %w", err)
		return
	}
	go roster.BeatLoop(ctx, r.pool, "机会面扫描", 30*time.Second, errc)
	for {
		interval := 60 * time.Minute
		if v, err := r.cfg.GetFloat("research.oppsurface.interval_min"); err == nil && v > 0 {
			interval = time.Duration(v * float64(time.Minute))
		}
		r.watch.SetBeat(interval)
		r.watch.Check(ctx)
		if err := r.scan(ctx); err != nil {
			errc <- fmt.Errorf("oppsurface: %w", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval): // sched-exempt-ok 机会面无推送源——周期枚举唯一径（D-0008-B 慢拍）
		}
	}
}

// scan 一拍：五面取数→纯函数折算→排序→ops_event 量表行。
func (r *Runner) scan(ctx context.Context) error {
	to := 8 * time.Minute
	if v, err := r.cfg.GetFloat("oppsurface.scan_timeout_s"); err == nil && v > 0 {
		to = time.Duration(v) * time.Second
	}
	sctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	ctx = sctx

	if v, err := r.cfg.GetFloat("research.oppsurface.enabled"); err == nil && v == 0 {
		return nil // 显式退役闸（热启可关——臂静默非死；数值形同 btc_disp 先例）
	}

	var rows []Row
	counts := map[string]any{}

	funding, err := r.fundingPrints(ctx)
	if err != nil {
		return fmt.Errorf("funding 面取数: %w", err)
	}
	fb := BuildFunding(funding)
	rows = append(rows, fb...)
	counts["funding"] = map[string]any{"scanned": len(funding), "emitted": len(fb)}

	earn, err := r.earnQuotes(ctx)
	if err != nil {
		return fmt.Errorf("earn 面取数: %w", err)
	}
	eb := BuildEarn(earn)
	rows = append(rows, eb...)
	counts["earn"] = map[string]any{"scanned": len(earn), "emitted": len(eb)}

	dcdRows, dcdStats, err := r.dcdRows(ctx)
	if err != nil {
		return fmt.Errorf("dcd 面取数: %w", err)
	}
	rows = append(rows, dcdRows...)
	counts["dcd"] = dcdStats

	spread, err := r.spreadRows(ctx)
	if err != nil {
		return fmt.Errorf("spread 面取数: %w", err)
	}
	rows = append(rows, spread...)
	counts["spread"] = map[string]any{"emitted": len(spread)}

	hypos, err := r.hypothesisRows(ctx)
	if err != nil {
		log.Printf("WARN [research/oppsurface] hypothesis 面取数败（面缺席不炸全拍）: %v", err)
	} else {
		hb := BuildHypothesis(hypos)
		rows = append(rows, hb...)
		counts["hypothesis"] = map[string]any{"scanned": len(hypos), "emitted": len(hb)}
	}

	SortRows(rows)
	const cap = 200
	show := rows
	if len(show) > cap {
		show = show[:cap]
	}
	return r.emit(ctx, counts, show, len(rows))
}

// emit 量表行落 ops_event（fin 正本池——fin 缺席=写径缺 WARN 不炸
// 评估主径，同 dcd emitQuoteFace 先例）。
func (r *Runner) emit(ctx context.Context, counts map[string]any, rows []Row, total int) error {
	if r.fin == nil {
		r.rej.Inc("oppsurface_fin_missing")
		log.Printf("WARN [research/oppsurface] ops_event 写径缺（fin 池未挂）——行集产出但落行缺席")
		return nil
	}
	body := map[string]any{
		"asof":        time.Now().UTC().Format(time.RFC3339),
		"surfaces":    counts,
		"total":       total,
		"unevaluable": countUneval(rows),
		"params":      r.paramsEcho(),
		"sort":        "net_apr desc→capacity desc→evidence_ref",
		"disposition": "observe_only——菜单非裁定，零处置零提案写径",
		"rows":        rows,
	}
	note, _ := json.Marshal(body)
	_, err := r.fin.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('research/oppsurface','量表','opp_surface',$1)`, string(note))
	if err != nil {
		r.rej.Inc("oppsurface_emit_err")
	}
	return err
}

func countUneval(rows []Row) int {
	n := 0
	for _, r := range rows {
		if r.Unevaluable {
			n++
		}
	}
	return n
}

// paramsEcho 判据回显（审计面——行集可复算口径同帧载）。
func (r *Runner) paramsEcho() map[string]any {
	return map[string]any{
		"interval_min":   r.cfgFloatOr("research.oppsurface.interval_min", 60),
		"spread_fee_bps": r.cfgFloatOr("research.oppsurface.spread_fee_bps", 10),
		"spread_horizon": r.cfgFloatOr("research.oppsurface.spread_horizon_days", 7),
		"dcd_yield": map[string]any{
			"anchor_mult": r.cfgFloatOr("research.dcd.yield_anchor_mult", 1.15),
			"apr_mult":    r.cfgFloatOr("research.dcd.yield_apr_mult", 3),
			"anchor_px":   r.cfgFloatOr("research.dcd.yield_anchor_px", 0),
		},
	}
}

func (r *Runner) cfgFloatOr(key string, def float64) float64 {
	if v, err := r.cfg.GetFloat(key); err == nil {
		return v
	}
	return def
}
