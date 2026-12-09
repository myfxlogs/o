// evladder_dcd.go —— DCD tier2 shadow 族证据读段（O-71170）：
// 归因腿窗读（position_ref 直挂∪source_ref→ordId→exec→position 链——
// 历史 NULL 腿经链可溯不回写，append-only 禁 UPDATE）+伞下仓位/留痕
// 原料+evlDcdTier2Evidence 四维装配+机读附注段（dep/npos/dw/dist/k/
// din/dout/iy/conv——spec 钉输入契约字段全载，不足如实 nan/缺省）。
package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"o/internal/platform/evstat"
	"o/internal/portfolio/evladder"
)

// dcdTier2Umbrella 伞策略 template_ref（internal/earn tier2StrategyTemplate
// 同值——cmd/core 不可达包内私有常量，键域钉死单点注释防第二口径漂移）。
const dcdTier2Umbrella = "earn_tier2"

// dcdTier2Leg 归因现金腿行（窗内——kind/ccy/amt/occurred）。
type dcdTier2Leg struct {
	kind string
	ccy  string
	amt  float64
	ts   time.Time
}

// dcdTier2Legs DCD tier2 归因腿窗读——双归因径 UNION 天然去重：
// ① position_ref 直挂伞下仓（O-71170 修复后新腿）；
// ② position_ref IS NULL 历史腿经 source_ref→dcd 凭据(ordId)→
//
//	fin_execution.venue_ord_id→fin_position→伞策略链可溯。
//
// 腿 kind 闭集 dcd_out/dcd_in/interest——conversion 回款杂币腿同集
// （ccy 非 USDT/USD 如实分列 conv 附注，不入 USD 净额不虚构等值）。
func (c coreService) dcdTier2Legs(ctx context.Context, windowDays int) ([]dcdTier2Leg, error) {
	rows, err := c.pool.Query(ctx, `WITH attr AS (
		SELECT c.id FROM fin_cashflow c
		JOIN fin_position p ON p.id=c.position_ref
		JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE s.template_ref='earn_tier2'
		  AND c.kind IN ('dcd_out','dcd_in','interest')
		UNION
		SELECT c.id FROM fin_cashflow c
		JOIN fin_risk_decision r ON r.id=c.source_ref
		  AND r.intent->>'op' IN ('dcd_baseline','dcd_settle')
		JOIN fin_execution e ON e.venue_ord_id = r.intent->>'ordId'
		JOIN fin_position p ON p.execution_id=e.id
		JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE c.position_ref IS NULL AND s.template_ref='earn_tier2'
		  AND c.kind IN ('dcd_out','dcd_in','interest'))
		SELECT c.kind,c.ccy,c.amount::float8,c.occurred_at
		FROM fin_cashflow c JOIN attr a ON a.id=c.id
		WHERE c.occurred_at > now() - make_interval(days=>$1)
		ORDER BY c.occurred_at`, windowDays)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dcdTier2Leg
	for rows.Next() {
		var l dcdTier2Leg
		if err := rows.Scan(&l.kind, &l.ccy, &l.amt, &l.ts); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// dcdTier2Pos 伞下仓位行（全态——dep/wl 只计非终态，存活/样本用全量）。
type dcdTier2Pos struct {
	id       int64
	instID   string
	notional float64
	state    string
	openedAt time.Time
}

// dcdTier2Positions 伞下仓位全量读（fin_position.strategy_ref→伞
// template_ref 键域——id 不钉死值，同 tier2Committed 口径）。
func (c coreService) dcdTier2Positions(ctx context.Context) ([]dcdTier2Pos, error) {
	rows, err := c.pool.Query(ctx, `SELECT p.id,p.inst_id,p.notional_usd::float8,
		p.state,p.opened_at FROM fin_position p
		JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE s.template_ref=$1 ORDER BY p.id`, dcdTier2Umbrella)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dcdTier2Pos
	for rows.Next() {
		var p dcdTier2Pos
		if err := rows.Scan(&p.id, &p.instID, &p.notional, &p.state, &p.openedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// dcdTier2LatestBook 末笔 dcd_open 量化留痕原料（APR/dist/strike/spot/
// worst_loss——tier2Book intent 键域；历史三仓缺行=全 nan 如实缺席，
// O-71170 不补伪历史 decision）。读败=零值降级不拖垮证据主链。
func (c coreService) dcdTier2LatestBook(ctx context.Context) (dist, strike, spot, apr string) {
	_ = c.pool.QueryRow(ctx, `SELECT COALESCE(intent->>'dist_pct',''),
		COALESCE(intent->>'strike',''),COALESCE(intent->>'spot',''),
		COALESCE(intent->>'apr','') FROM fin_risk_decision
		WHERE intent->>'kind'='earn_tier2' AND intent->>'op'='dcd_open'
		ORDER BY id DESC LIMIT 1`).Scan(&dist, &strike, &spot, &apr)
	return
}

// dcdF64KV 机读数值化——空/不可解析→NaN（附注段如实 nan 不虚构 0）。
func dcdF64KV(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// evlDcdTier2Evidence dcd:<venue>:tier2 四维装配——统计维=归因腿
// 日 USD 净额聚类（earn 族 usd_day 同构：ClosedN=EntryDays=腿活跃日数，
// Wins=净>0 日）；窗覆盖=腿活跃日 regime 掩码；时间=首仓/首腿存活；
// 成本=日均净额。附注段 extra=dep/npos/dw/dist/k/spot/apr/din/dout/iy/
// conv——spec 输入契约字段机读全载。
func (c coreService) evlDcdTier2Evidence(ctx context.Context, key string,
	cfg evladderCfg, regimes map[string]int, now time.Time) (evladder.Input, string, error) {
	var in evladder.Input
	in.Time.WindowDays = cfg.windowDay
	in.Stat.RetDenomUSD = math.NaN() // usd_day 无资本分母口径（allocin 恒等 1）
	venue, arm, ok := strings.Cut(strings.TrimPrefix(key, "dcd:"), ":")
	if !ok || venue == "" || arm != "tier2" {
		return in, "", fmt.Errorf("dcd key 形不符 %q", key)
	}
	legs, err := c.dcdTier2Legs(ctx, cfg.windowDay)
	if err != nil {
		return in, "", err
	}
	pos, err := c.dcdTier2Positions(ctx)
	if err != nil {
		return in, "", err
	}
	// 日 USD 净额+kind 窗合计+conversion 分列（非 USDT/USD 腿不入
	// 净额——币种/数量如实附注，USD 等值不虚构待价源）。
	daySet := map[string]bool{}
	dayNet := map[string]float64{}
	kindWin := map[string]float64{}
	convSum := map[string]float64{}
	var firstLeg *time.Time
	for _, l := range legs {
		ds := l.ts.UTC().Format("2006-01-02")
		daySet[ds] = true
		if firstLeg == nil || l.ts.Before(*firstLeg) {
			t := l.ts
			firstLeg = &t
		}
		if l.ccy == "USDT" || l.ccy == "USD" {
			dayNet[ds] += l.amt
			kindWin[l.kind] += l.amt
		} else {
			convSum[l.ccy] += l.amt
		}
	}
	days := make([]string, 0, len(daySet))
	for d := range daySet {
		days = append(days, d)
	}
	sort.Strings(days)
	xs := make([]float64, 0, len(days))
	wins := 0
	for _, d := range days {
		v := dayNet[d]
		xs = append(xs, v)
		if v > 0 {
			wins++
		}
	}
	n, mean, sd, t, _, _ := evstat.ClusterStat(xs)
	in.Stat.ClosedN, in.Stat.EntryDays, in.Stat.Wins = n, n, wins
	in.Stat.MeanR, in.Stat.TStat = mean, t
	if n > 1 {
		in.Stat.WilsonLB = evstat.BinomLB(wins, n, 1.645)
		in.Stat.NeedN = evstat.NeedN(mean, sd, 1.645)
	} else {
		in.Stat.WilsonLB, in.Stat.NeedN = math.NaN(), -1
	}
	in.Window.RegimeMask, in.Window.ActiveDays = evlActiveMask(days, regimes)
	// 存活锚=首仓 opened_at 与首腿孰早（仓先于腿是常态——申购腿
	// 经 recon 补挂可能晚于仓建）。
	var first *time.Time
	for _, p := range pos {
		if first == nil || p.openedAt.Before(*first) {
			t := p.openedAt
			first = &t
		}
	}
	if firstLeg != nil && (first == nil || firstLeg.Before(*first)) {
		first = firstLeg
	}
	in.Time.SurvivalDays, in.Time.RetireEvents = evlSurvival(first, now), 0
	in.Cost = evlNetCost(mean)
	// 附注段原料：dep=非终态名义合计（本金占用）、dw=最大单仓名义
	// （worst_loss=名义上界——Tier2Spec.WorstLoss=NotionalUSD 设计钉）、
	// dist/k/spot/apr=末笔留痕（缺席 nan）、din/dout/iy=窗 kind 合计、
	// conv=非稳定币回款币种:数量并集。
	var dep, dw float64
	npos := 0
	for _, p := range pos {
		if p.state == "closed" || p.state == "orphaned" {
			continue
		}
		dep += p.notional
		npos++
		if p.notional > dw {
			dw = p.notional
		}
	}
	dist, strike, spot, apr := c.dcdTier2LatestBook(ctx)
	convKeys := make([]string, 0, len(convSum))
	for k := range convSum {
		convKeys = append(convKeys, k)
	}
	sort.Strings(convKeys)
	conv := make([]string, 0, len(convKeys))
	for _, k := range convKeys {
		conv = append(conv, fmt.Sprintf("%s:%s", k, evlF(convSum[k])))
	}
	extra := fmt.Sprintf("dep=%s npos=%d dw=%s dist=%s k=%s spot=%s apr=%s din=%s dout=%s iy=%s",
		evlF(dep), npos, evlF(dw), evlF(dcdF64KV(dist)), evlF(dcdF64KV(strike)),
		evlF(dcdF64KV(spot)), evlF(dcdF64KV(apr)),
		evlF(kindWin["dcd_in"]), evlF(kindWin["dcd_out"]), evlF(kindWin["interest"]))
	if len(conv) > 0 {
		extra += " conv=" + strings.Join(conv, "|")
	}
	return in, extra, nil
}
