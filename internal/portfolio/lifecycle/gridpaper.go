// gridpaper.go —— grid_spot paper/probe 撮合记账臂（O-70410）：
// 判词证据 band/档数+paper 配额投入→OKX 算术网格 quote 模式仿真→fin_paper_fill。
// venue 语义锚=OKX spot grid FAQ：quote 模式初始化在每个网格下沿挂买，
// 市价≤买档的理论买单立即按市价成交，买成后上一档挂卖；档量=quote投入/Σ下沿买价。
// 数据面=md_klines 1D confirmed（库内唯一网格史）；日内高低先后不可知，
// 故同格同棒至多一动；首锚=首张 post-entry 确认棒开盘（跨入场棒不追溯）。
// trade 行载 side/px/qty/fee/slippage 参数（amount=0——本金流非损益）；权益每棒一笔 kind='pnl'。
package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

const gridPaperModel = "okx_spot_grid_arithmetic_conservative_intrabar_v1"

type gridPaperEvidence struct {
	BandLo  float64 `json:"band_lo"`
	BandHi  float64 `json:"band_hi"`
	NLines  int     `json:"n_lines"`
	Capital float64 `json:"capital"`
	FeeRT   float64 `json:"fee_rt"`
}

type gridPaperBar struct {
	ts         time.Time
	o, h, l, c float64
}
type gridPaperEvent struct {
	kind   string
	amount float64
	detail map[string]any
	ts     time.Time
}
type gridPaperLot struct {
	level  int
	qty    float64
	buyPx  float64
	sellPx float64
}
type gridPaperSim struct {
	levels                      []float64
	cash, base, equity, gridQty float64
	feeRT                       float64
	slipBps                     float64
	slipSrc                     string
	initialized                 bool
	openBuy                     map[int]bool
	lots                        map[int]*gridPaperLot
	events                      []gridPaperEvent
}

func newGridPaperSim(ev gridPaperEvidence, slipBps float64, slipSrc string) (*gridPaperSim, error) {
	if ev.BandLo <= 0 || ev.BandHi <= ev.BandLo || ev.NLines < 2 || ev.FeeRT < 0 {
		return nil, fmt.Errorf("band/档数/费率参数不合")
	}
	capital := ev.Capital
	if capital <= 0 {
		return nil, fmt.Errorf("capital 缺")
	}
	levels := make([]float64, ev.NLines+1)
	step := (ev.BandHi - ev.BandLo) / float64(ev.NLines)
	for i := range levels {
		levels[i] = ev.BandLo + float64(i)*step
	}
	levelSum := float64(ev.NLines) * (2*ev.BandLo + float64(ev.NLines-1)*step) / 2
	return &gridPaperSim{levels: levels, cash: capital, equity: capital,
		gridQty: capital / levelSum, feeRT: ev.FeeRT, slipBps: slipBps, slipSrc: slipSrc,
		openBuy: map[int]bool{}, lots: map[int]*gridPaperLot{}}, nil
}

func (g *gridPaperSim) emit(kind string, amount float64, ts time.Time, detail map[string]any) {
	detail["grid_sim"] = gridPaperModel
	detail["event_ts_model"] = "bar_close_upper_bound"
	g.events = append(g.events, gridPaperEvent{kind: kind, amount: amount, detail: detail, ts: ts})
}

func (g *gridPaperSim) init(refPx float64, ts time.Time, barTs time.Time) {
	for i := 0; i < len(g.levels)-1; i++ {
		if g.levels[i] >= refPx*(1-1e-12) {
			g.buy(i, refPx, ts, barTs, true) // OKX FAQ：市价≤理论买档=初始化即按市价成
		} else {
			g.openBuy[i] = true
		}
	}
	g.initialized = true
}

func (g *gridPaperSim) buy(level int, refPx float64, ts time.Time, barTs time.Time, initial bool) {
	if _, ok := g.lots[level]; ok {
		return
	}
	fillPx := refPx * (1 + g.slipBps/1e4)
	qty := g.gridQty
	cost := qty * fillPx
	feeBase := qty * g.feeRT // OKX 缺省 feeType=0：买费扣 base 实收量
	netQty := qty - feeBase
	g.cash -= cost
	g.base += netQty
	sellPx := g.levels[level+1]
	g.lots[level] = &gridPaperLot{level: level, qty: netQty, buyPx: fillPx, sellPx: sellPx}
	delete(g.openBuy, level)
	g.emit("trade", 0, ts, map[string]any{
		"side": "buy", "level": level, "limit_px": g.levels[level], "ref_px": refPx,
		"fill_px": fillPx, "qty": qty, "net_qty": netQty, "notional_usd": cost,
		"fee_base": feeBase, "fee_usd": feeBase * fillPx, "fee_type": "received_base_default",
		"slippage_bps": g.slipBps, "slippage_src": g.slipSrc, "sell_level": sellPx,
		"initial": initial, "bar_open_ts": barTs.Format(time.RFC3339),
	})
}

func (g *gridPaperSim) sell(lot *gridPaperLot, ts time.Time, barTs time.Time) {
	fillPx := lot.sellPx * (1 - g.slipBps/1e4)
	proceeds := lot.qty * fillPx
	fee := proceeds * g.feeRT
	g.cash += proceeds - fee
	g.base -= lot.qty
	if g.base < 1e-12 {
		g.base = 0
	}
	delete(g.lots, lot.level)
	g.openBuy[lot.level] = true
	g.emit("trade", 0, ts, map[string]any{
		"side": "sell", "level": lot.level, "limit_px": lot.sellPx, "fill_px": fillPx,
		"qty": lot.qty, "proceeds_usd": proceeds, "fee_usd": fee,
		"slippage_bps": g.slipBps, "slippage_src": g.slipSrc, "buy_px": lot.buyPx,
		"bar_open_ts": barTs.Format(time.RFC3339),
	})
}

func (g *gridPaperSim) processBar(b gridPaperBar) {
	closeTs := b.ts.Add(24 * time.Hour)
	if !g.initialized {
		g.init(b.o, closeTs, b.ts)
	}
	touched := map[int]bool{} // 日内高低先后不可知——一格一棒至多一动，禁虚构翻单序
	keys := make([]int, 0, len(g.lots))
	for k := range g.lots {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys { // 先卖：只吃棒初已持仓/初始化仓
		lot := g.lots[k]
		if lot != nil && b.h >= lot.sellPx {
			g.sell(lot, closeTs, b.ts)
			touched[k] = true
		}
	}
	buys := make([]int, 0, len(g.openBuy))
	for k := range g.openBuy {
		buys = append(buys, k)
	}
	sort.Ints(buys)
	for _, k := range buys {
		if g.openBuy[k] && !touched[k] && b.l <= g.levels[k] {
			g.buy(k, g.levels[k], closeTs, b.ts, false)
		}
	}
	equity := g.cash + g.base*b.c
	delta := equity - g.equity
	g.equity = equity
	g.emit("pnl", delta, closeTs, map[string]any{
		"close": b.c, "cash_usd": g.cash, "base_qty": g.base,
		"base_value_usd": g.base * b.c, "equity_usd": equity,
		"bar_open_ts": b.ts.Format(time.RFC3339), "open_buys": len(g.openBuy),
		"open_lots": len(g.lots),
	})
}

func simulateGridPaper(ev gridPaperEvidence, slipBps float64, slipSrc string, bars []gridPaperBar) ([]gridPaperEvent, error) {
	g, err := newGridPaperSim(ev, slipBps, slipSrc)
	if err != nil {
		return nil, err
	}
	for _, b := range bars {
		g.processBar(b)
	}
	return g.events, nil
}

// gridPaperSlipBps 单边滑点率——friction_slip_bps.<venue> 是往返口径，
// 半率入单边；缺=unmeasured buffer 半率（friction.go 同源不另造字面量）。
func (r *Runner) gridPaperSlipBps() (float64, string) {
	rt := frictionBufferBps
	src := "default_unmeasured_buffer"
	if v, err := r.cfg.GetFloat("lifecycle.friction_slip_bps.okx"); err == nil && v >= 0 {
		rt = v
		src = "config:lifecycle.friction_slip_bps.okx"
	}
	return rt / 2, src
}

// gridPaperAccounting grid_spot paper/probe 记账拍（非致命位同族惯例）。
func (r *Runner) gridPaperAccounting(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT s.id, s.inst_id, s.notional_usd, s.entered_at, e.evidence
		FROM fin_strategy s
		JOIN fin_proposal p ON p.id=s.proposal_ref
		JOIN fin_opp_eval e ON e.id=p.eval_id
		WHERE s.template_ref='grid_spot' AND s.state IN ('paper','probe')`)
	if err != nil {
		return err
	}
	type cand struct {
		id       int64
		inst     string
		notional float64
		entered  time.Time
		evidence []byte
	}
	var cs []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.inst, &c.notional, &c.entered, &c.evidence); err != nil {
			rows.Close()
			return err
		}
		cs = append(cs, c)
	}
	rows.Close()
	for _, c := range cs {
		if err := r.gridPaperOne(ctx, c.id, c.inst, c.notional, c.entered, c.evidence); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) gridPaperOne(ctx context.Context, sid int64, inst string, notional float64, entered time.Time, evb []byte) error {
	var ev gridPaperEvidence
	if err := json.Unmarshal(evb, &ev); err != nil {
		r.rej.Inc("grid_paper_evidence_missing")
		return nil
	}
	ev.Capital = notional // paper 沙盒本金=fin_strategy 配额；evidence.capital 只是研究回放规模
	bars, err := r.gridPaperBars(ctx, inst, entered)
	if err != nil {
		return err
	}
	if len(bars) == 0 {
		r.rej.Inc("grid_paper_bars_missing")
		return nil
	}
	slipBps, slipSrc := r.gridPaperSlipBps()
	events, err := simulateGridPaper(ev, slipBps, slipSrc, bars)
	if err != nil {
		r.rej.Inc("grid_paper_evidence_missing")
		return nil
	}
	var last time.Time
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(max(ts),'epoch'::timestamptz) FROM fin_paper_fill
		WHERE strategy_id=$1 AND detail->>'grid_sim'=$2`, sid, gridPaperModel).Scan(&last); err != nil {
		return err
	}
	var fresh []gridPaperEvent
	for _, e := range events {
		if e.ts.After(last) {
			fresh = append(fresh, e)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		for _, e := range fresh {
			detail, _ := json.Marshal(e.detail)
			if _, err := tx.Exec(ctx, `INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd,detail,ts)
				VALUES($1,$2,$3,$4,$5,$6)`, sid, e.kind, inst, e.amount, detail, e.ts); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Runner) gridPaperBars(ctx context.Context, inst string, entered time.Time) ([]gridPaperBar, error) {
	rows, err := r.pool.Query(ctx, `SELECT ts,o,h,l,c FROM md_klines
		WHERE venue='okx' AND inst_id=$1 AND bar='1D' AND confirm AND ts>=$2
		ORDER BY ts`, inst, entered)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bars []gridPaperBar
	for rows.Next() {
		var b gridPaperBar
		if err := rows.Scan(&b.ts, &b.o, &b.h, &b.l, &b.c); err != nil {
			return nil, err
		}
		bars = append(bars, b)
	}
	return bars, rows.Err()
}
