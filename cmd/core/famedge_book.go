// famedge_book.go —— 族证据账量表 DB 读段（工单O-52776）：
// 纸簿段（30 UTC 日窗名义归一聚类）+真簿段（90 日窗 R 倍数入场日
// 聚类）——纯读，无写、无闸接。三件拆分因 check-lines 新件≤300 棘轮。
package main

import (
	"context"
	"math"
	"sort"
	"time"

	"o/internal/platform/evstat"
)

// famEdgePaper 纸簿段——日 pnl÷日在册名义=日收益，30 UTC 日窗聚类。
func (c coreService) famEdgePaper(ctx context.Context, fam string, pStart, pEnd time.Time) (*famEdgePaperSec, error) {
	rows, err := c.pool.Query(ctx, `SELECT (f.ts AT TIME ZONE 'UTC')::date AS d,
		sum(f.amount_usd)::float8
		FROM fin_paper_fill f JOIN fin_strategy s ON f.strategy_id=s.id
		WHERE s.template_ref=$1 AND f.kind IN ('pnl','fee','funding','swap')
		  AND f.ts>=$2 AND f.ts<$3 GROUP BY 1`, fam, pStart, pEnd)
	if err != nil {
		return nil, err
	}
	pnl := map[string]float64{}
	for rows.Next() {
		var d time.Time
		var v float64
		if err := rows.Scan(&d, &v); err != nil {
			rows.Close()
			return nil, err
		}
		pnl[d.UTC().Format("2006-01-02")] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	srows, err := c.pool.Query(ctx, `SELECT s.notional_usd::float8, s.direction,
		(s.created_at AT TIME ZONE 'UTC')::date,
		(SELECT min(t.ts) FROM fin_strategy_transition t
			WHERE t.strategy_id=s.id AND t.from_state='paper')
		FROM fin_strategy s WHERE s.template_ref=$1`, fam)
	if err != nil {
		return nil, err
	}
	var ivs []famEdgeInterval
	for srows.Next() {
		var iv famEdgeInterval
		var start time.Time
		var leave *time.Time
		if err := srows.Scan(&iv.notional, &iv.dir, &start, &leave); err != nil {
			srows.Close()
			return nil, err
		}
		iv.start = start.UTC().Format("2006-01-02")
		if leave != nil {
			iv.leave = leave.UTC().Format("2006-01-02")
		}
		ivs = append(ivs, iv)
	}
	srows.Close()
	if err := srows.Err(); err != nil {
		return nil, err
	}

	days := famEdgeDays(pStart, pEnd)
	sec := &famEdgePaperSec{rdMap: map[string]float64{}, denomUSD: math.NaN()}
	var denSum float64
	for _, d := range days {
		var n float64
		for _, iv := range ivs {
			if iv.start <= d && (iv.leave == "" || d <= iv.leave) {
				n += iv.notional
			}
		}
		sec.sumUSD += pnl[d]
		if n > 0 {
			r := pnl[d] / n
			sec.rd = append(sec.rd, r)
			sec.rdMap[d] = r
			denSum += n
		}
	}
	if len(sec.rd) > 0 {
		sec.denomUSD = denSum / float64(len(sec.rd))
	}
	// 头2日占比=最大两个正 pnl_d 之和/Σpnl_d（Σ≤0 记 n/a=NaN）
	pos := make([]float64, 0, len(days))
	for _, d := range days {
		if pnl[d] > 0 {
			pos = append(pos, pnl[d])
		}
	}
	if sec.sumUSD > 0 {
		sort.Sort(sort.Reverse(sort.Float64Slice(pos)))
		top := 0.0
		for i := 0; i < len(pos) && i < 2; i++ {
			top += pos[i]
		}
		sec.top2 = top / sec.sumUSD
	} else {
		sec.top2 = math.NaN()
	}
	// 空头占比+件数=窗内纸面期相交策略集
	winFirst, winLast := days[0], days[len(days)-1]
	var shorts float64
	for _, iv := range ivs {
		if iv.start <= winLast && (iv.leave == "" || iv.leave >= winFirst) {
			sec.nStrat++
			if iv.dir == "short_perp" {
				shorts++
			}
		}
	}
	if sec.nStrat > 0 {
		sec.shortPC = shorts / float64(sec.nStrat)
	}
	n, mean, sd, t, lb, _ := evstat.ClusterStat(sec.rd)
	sec.nDays, sec.mean, sec.sd, sec.t, sec.lb = n, mean, sd, t, lb
	return sec, nil
}

// famEdgeReal 真簿段——已平仓 R 倍数按入场日（opened_at UTC 日）聚类。
func (c coreService) famEdgeReal(ctx context.Context, fam string, stop float64) (*famEdgeRealSec, error) {
	rows, err := c.pool.Query(ctx, `SELECT p.id, p.notional_usd::float8, p.opened_at
		FROM fin_position p JOIN fin_strategy s ON p.strategy_ref=s.id
		WHERE s.template_ref=$1 AND p.closed_at IS NOT NULL
		  AND p.closed_at > now() - interval '90 days'
		  AND s.template_ref NOT LIKE 'simdrill%' AND s.venue <> 'sim'`, fam)
	if err != nil {
		return nil, err
	}
	type pos struct {
		id       int64
		notional float64
		opened   time.Time
	}
	var ps []pos
	ids := make([]int64, 0, 8)
	for rows.Next() {
		var p pos
		if err := rows.Scan(&p.id, &p.notional, &p.opened); err != nil {
			rows.Close()
			return nil, err
		}
		ps = append(ps, p)
		ids = append(ids, p.id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sec := &famEdgeRealSec{closed: len(ps), meanR: math.NaN(), tR: math.NaN(),
		lbR: math.NaN(), ubR: math.NaN(), winLB: math.NaN(), needN: -1}
	if len(ps) == 0 {
		sec.verdict = famEdgeVerdict(0, 0, math.NaN(), math.NaN())
		return sec, nil
	}
	net := map[int64]float64{}
	crows, err := c.pool.Query(ctx, `SELECT position_ref, sum(amount)::float8
		FROM fin_cashflow WHERE position_ref=ANY($1)
		  AND kind IN ('trade_pnl','fee','funding_settle') AND ccy IN ('USDT','USD')
		GROUP BY 1`, ids)
	if err != nil {
		return nil, err
	}
	for crows.Next() {
		var pid int64
		var v float64
		if err := crows.Scan(&pid, &v); err != nil {
			crows.Close()
			return nil, err
		}
		net[pid] = v
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return nil, err
	}
	dayR := map[string][]float64{}
	for _, p := range ps {
		n := net[p.id]
		sec.sumUSD += n
		if n > 0 {
			sec.wins++
		}
		if p.notional > 0 && stop > 0 {
			r := n / (p.notional * stop)
			sec.sumR += r
			d := p.opened.UTC().Format("2006-01-02")
			dayR[d] = append(dayR[d], r)
		}
	}
	days := make([]string, 0, len(dayR))
	for d := range dayR {
		days = append(days, d)
	}
	sort.Strings(days)
	xs := make([]float64, 0, len(days))
	for _, d := range days {
		m, _ := evstat.MeanSD(dayR[d])
		xs = append(xs, m)
	}
	n, mean, sd, t, lb, ub := evstat.ClusterStat(xs)
	sec.entryDays, sec.meanR, sec.sdR = n, mean, sd
	sec.tR, sec.lbR, sec.ubR = t, lb, ub
	sec.winLB = evstat.BinomLB(sec.wins, sec.closed, 1.645)
	sec.needN = evstat.NeedN(mean, sd, 1.645)
	sec.verdict = famEdgeVerdict(sec.closed, sec.entryDays, lb, ub)
	return sec, nil
}
