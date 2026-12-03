// allocin_dims.go —— 引擎输入卡 DB 读段下半+三族装配器
// （工单O-54616 拆件：book 棘轮≤300——net/risk/cap/corr 读面留
// allocin_book.go，本件=liq/cost 读面+族级装配编排）。
// 纯读无写无闸接——判读全归 allocin 纯函数+canonical 钦定式。
package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"o/internal/portfolio/allocin"
)

// ainStratIn strat:<template> 六维装配——net/risk/cap/corr/liq/cost。
func (c coreService) ainStratIn(ctx context.Context, s evlSubj, in *allocin.In,
	cfg ainCfg, evlCfg evladderCfg, rcpCfg rcpCfg,
	series map[string]map[string]float64, bots []ainBot, now time.Time) {
	ev, evErr := c.ainEvidence(ctx, s, evlCfg, now)
	if evErr != nil {
		in.NetState = "error" // 成本维独立读面不被证据败连坐
	} else {
		in.NetMean, in.NetUnit, in.NetN, in.NetDenom, in.NetState = ainNetFields(s, ev)
	}
	r, u, src, st := c.ainRisk(ctx, s)
	in.RUnitUSD, in.UnitNotionalUSD, in.ResolveSrc, in.RiskState = r, u, src, st
	if in.NetUnit == "R" && r > 0 {
		in.NetDenom = r // R 口径分母=1R USD（riskunit 同源解析不重复造）
	}
	usd, vol, m, cst, paper := c.ainCap(ctx, s, s.act, cfg)
	in.CapUSD, in.CapVol24h, in.CapMethod, in.CapState, in.CapPaperOnly = usd, vol, m, cst, paper
	cl, self, cs := c.ainCorr(s, rcpCfg, bots)
	in.CorrCluster, in.CorrSelf, in.CorrAll, in.CorrMinObs, in.CorrState =
		cl, self, series, rcpCfg.caps.MinCorrObs, cs
	days, bps, lm, lst := c.ainStratLiq(ctx, s, cfg, rcpCfg)
	in.LiqExitDays, in.LiqExitCostBps, in.LiqMethod, in.LiqState = days, bps, lm, lst
	cn, cg, cunit, cwin, cst2 := c.ainStratCost(ctx, s)
	in.CostNet, in.CostGross, in.CostUnit, in.CostWindow, in.CostState =
		cn, cg, cunit, cwin, cst2
}

// ainBotIn bot:<venue>:<inst> 六维装配。
func (c coreService) ainBotIn(ctx context.Context, s evlSubj, in *allocin.In,
	cfg ainCfg, evlCfg evladderCfg, rcpCfg rcpCfg,
	series map[string]map[string]float64, bots []ainBot, now time.Time) {
	ev, evErr := c.ainEvidence(ctx, s, evlCfg, now)
	if evErr != nil {
		in.NetState, in.CostState = "error", "error"
	} else {
		in.NetMean, in.NetUnit, in.NetN, in.NetDenom, in.NetState = ainNetFields(s, ev)
		if ev.Stat.ClosedN == 0 {
			in.CostState = "missing" // 窗内零样本不虚构零净额
		} else {
			in.CostNet, in.CostGross = ev.Stat.PaperNetUSD, math.NaN()
			in.CostUnit, in.CostWindow, in.CostState = "usd", evlCfg.windowDay, ""
		}
	}
	in.RUnitUSD, in.UnitNotionalUSD, in.ResolveSrc, in.RiskState =
		0, 0, "na", "na" // 族类无 R_unit 估算器钦定 unknown
	usd, vol, m, cst, _ := c.ainCap(ctx, s, s.act, cfg)
	in.CapUSD, in.CapVol24h, in.CapMethod, in.CapState = usd, vol, m, cst
	cl, self, cs := c.ainCorr(s, rcpCfg, bots)
	in.CorrCluster, in.CorrSelf, in.CorrAll, in.CorrMinObs, in.CorrState =
		cl, self, series, rcpCfg.caps.MinCorrObs, cs
	days, bps, lm, lst := c.ainBotLiq(ctx, s, cfg)
	in.LiqExitDays, in.LiqExitCostBps, in.LiqMethod, in.LiqState = days, bps, lm, lst
}

// ainEarnIn earn:<venue>:<product> 六维装配。
func (c coreService) ainEarnIn(ctx context.Context, s evlSubj, in *allocin.In,
	cfg ainCfg, evlCfg evladderCfg, now time.Time) {
	ev, evErr := c.ainEvidence(ctx, s, evlCfg, now)
	if evErr != nil {
		in.NetState = "error" // 成本维独立读面不被证据败连坐
	} else {
		in.NetMean, in.NetUnit, in.NetN, in.NetDenom, in.NetState = ainNetFields(s, ev)
	}
	cn, cg, cunit, cwin, cst := c.ainEarnCost(ctx, s, evlCfg)
	in.CostNet, in.CostGross, in.CostUnit, in.CostWindow, in.CostState =
		cn, cg, cunit, cwin, cst
	in.RUnitUSD, in.ResolveSrc, in.RiskState = 0, "na", "na"
	in.CapMethod, in.CapState = "", "na" // 产品帽无采集面钦定 unknown
	in.CorrState = "na"                  // 无独立组件钦定 unknown
	in.LiqExitDays, in.LiqExitCostBps, in.LiqMethod, in.LiqState =
		0, 0, "const_exit", "" // earn_flexible 活期赎回即时零费钦定
}

// ainStratLiq strat 流动性——const_exit：ExitDays=0，bps=族 venue
// 集 max（CFD 集{mt5,mt5xokx,cmc}→cfd 档；余→strat 档——canonical
// 类表钦定，混合 venue 保守向取 max）。
func (c coreService) ainStratLiq(ctx context.Context, s evlSubj, cfg ainCfg,
	rcpCfg rcpCfg) (days, bps float64, method, state string) {
	fam := strings.TrimPrefix(s.key, "strat:")
	venues, err := c.ainStratVenues(ctx, fam)
	if err != nil {
		return 0, 0, "", "error"
	}
	if len(venues) == 0 {
		return 0, 0, "", "missing"
	}
	bps = 0
	for _, v := range venues {
		vb := cfg.stratExitBps
		if rcpCfg.tax.CFDVenues[v] || v == "mt5" || v == "mt5xokx" {
			vb = cfg.cfdExitBps
		}
		if vb > bps {
			bps = vb
		}
	}
	return 0, bps, "const_exit", ""
}

// ainBotLiq bot 网格流动性——grid_span 估算式（canonical 钦定）：
// σ_d=近 sigmaDays 已收线棒 |ln(c_i/c_{i-1})| 中位；px=tick_scan
// .last 优先缺→最新 k 线收盘；edge=距带缘 ln 距离；ExitDays=edge/σ_d。
func (c coreService) ainBotLiq(ctx context.Context, s evlSubj,
	cfg ainCfg) (days, bps float64, method, state string) {
	venue, inst, ok := strings.Cut(strings.TrimPrefix(s.key, "bot:"), ":")
	if !ok {
		return 0, 0, "", "error"
	}
	var minS, maxS *string
	err := c.pool.QueryRow(ctx, `SELECT (params::jsonb)->>'minPx',
		(params::jsonb)->>'maxPx' FROM fin_bot_order
		WHERE venue=$1 AND inst_id=$2 AND state='launched'
		ORDER BY launched_at DESC LIMIT 1`, venue, inst).Scan(&minS, &maxS)
	if err != nil || minS == nil || maxS == nil {
		return 0, 0, "", "missing"
	}
	minPx, e1 := strconv.ParseFloat(*minS, 64)
	maxPx, e2 := strconv.ParseFloat(*maxS, 64)
	if e1 != nil || e2 != nil || minPx <= 0 || maxPx <= minPx {
		return 0, 0, "", "missing"
	}
	px, perr := c.ainPx(ctx, venue, inst)
	if perr != nil || px <= 0 {
		return 0, 0, "", "missing"
	}
	sd, serr := c.ainSigmaD(ctx, venue, inst, cfg.sigmaDays)
	if serr != nil {
		return 0, 0, "", "missing"
	}
	if px <= minPx || px >= maxPx {
		return 0, cfg.gridExitBps, "grid_span", "" // 出界=已触发退出 0d
	}
	edge := math.Min(math.Log(px/minPx), math.Log(maxPx/px))
	return edge / sd, cfg.gridExitBps, "grid_span", ""
}

// ainPx 现价——md_tick_scan.last 优先；缺→md_klines 最新棒收盘
// （形成中亦可——现价近似，canonical 钦定序）。
func (c coreService) ainPx(ctx context.Context, venue, inst string) (float64, error) {
	var px *float64
	if err := c.pool.QueryRow(ctx, `SELECT last::float8 FROM md_tick_scan
		WHERE venue=$1 AND inst_id=$2`, venue, inst).Scan(&px); err == nil && px != nil {
		return *px, nil
	}
	if err := c.pool.QueryRow(ctx, `SELECT c::float8 FROM md_klines
		WHERE venue=$1 AND inst_id=$2 AND bar='1D'
		ORDER BY ts DESC LIMIT 1`, venue, inst).Scan(&px); err == nil && px != nil {
		return *px, nil
	}
	return 0, fmt.Errorf("no px")
}

// ainSigmaD 日波幅中位——近 n+1 个已收线 1D 棒收盘 |ln 比| 中位
// （canonical：<3 个有效日差→error 标缺）。
func (c coreService) ainSigmaD(ctx context.Context, venue, inst string, n int) (float64, error) {
	rows, err := c.pool.Query(ctx, `SELECT c::float8 FROM md_klines
		WHERE venue=$1 AND inst_id=$2 AND bar='1D' AND confirm=true
		ORDER BY ts DESC LIMIT $3`, venue, inst, n+1)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var closes []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err == nil {
			closes = append(closes, v)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var diffs []float64
	for i := 0; i+1 < len(closes); i++ {
		if closes[i] > 0 && closes[i+1] > 0 {
			diffs = append(diffs, math.Abs(math.Log(closes[i]/closes[i+1])))
		}
	}
	if len(diffs) < 3 {
		return 0, fmt.Errorf("sigma diffs %d<3", len(diffs))
	}
	sort.Float64s(diffs)
	return diffs[len(diffs)/2], nil
}

// ainStratCost strat 成本维——纸面窗 30d 毛/净双值 USD
// （gross=Σkind='pnl'，net=Σ(pnl+fee+funding+swap)——famedge 同
// 四类口径；窗内零 fill→missing 不虚构零成本）。
func (c coreService) ainStratCost(ctx context.Context, s evlSubj) (net, gross float64, unit string, win int, state string) {
	fam := strings.TrimPrefix(s.key, "strat:")
	var g, n float64
	var cnt int
	err := c.pool.QueryRow(ctx, `SELECT
		COALESCE(sum(f.amount_usd) FILTER (WHERE f.kind='pnl'),0),
		COALESCE(sum(f.amount_usd) FILTER (WHERE f.kind IN
			('pnl','fee','funding','swap')),0), count(*)
		FROM fin_paper_fill f JOIN fin_strategy s ON f.strategy_id=s.id
		WHERE s.template_ref=$1
		  AND f.ts > now() - make_interval(days=>$2)`,
		fam, famEdgePaperDays).Scan(&g, &n, &cnt)
	if err != nil {
		return 0, 0, "", 0, "error"
	}
	if cnt == 0 {
		return 0, 0, "", 0, "missing"
	}
	return n, g, "usd", famEdgePaperDays, ""
}

// ainEarnCost earn 成本维——窗利息合计 USD（无成本层 gross=net，
// CostUSD=0 由 costDelta 自出；窗内零利息→missing）。
func (c coreService) ainEarnCost(ctx context.Context, s evlSubj,
	evlCfg evladderCfg) (net, gross float64, unit string, win int, state string) {
	venue, _, ok := strings.Cut(strings.TrimPrefix(s.key, "earn:"), ":")
	if !ok {
		return 0, 0, "", 0, "error"
	}
	var sum *float64
	err := c.pool.QueryRow(ctx, `SELECT sum(amount)::float8 FROM fin_cashflow
		WHERE kind='interest' AND account_id=$1 AND ccy IN ('USDT','USD')
		  AND occurred_at > now() - make_interval(days=>$2)`,
		venue+":earn", evlCfg.windowDay).Scan(&sum)
	if err != nil {
		return 0, 0, "", 0, "error"
	}
	if sum == nil {
		return 0, 0, "", 0, "missing"
	}
	return *sum, *sum, "usd", evlCfg.windowDay, ""
}
