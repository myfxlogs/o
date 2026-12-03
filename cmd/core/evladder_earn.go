// evladder_earn.go —— earn 停泊族证据读段（O-54608 拆件：book 棘轮
// ≤300——regime/strat/bot 读面留 evladder_book.go，本件=earn 段）。
package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/platform/evstat"
	"o/internal/portfolio/evladder"
)

// evlEarnEvidence earn:<venue>:<product> 四维装配——fin_cashflow
// kind='interest' 日 USD 序列（账户面=venue||':earn' 派生——okx:earn
// 册内先例）；统计维=日利息聚类，MeanR=日均 USD（无 NAV 分母——
// 收益率维=缺口如实记不虚构）。
func (c coreService) evlEarnEvidence(ctx context.Context, key string,
	cfg evladderCfg, regimes map[string]int, now time.Time) (evladder.Input, error) {
	var in evladder.Input
	in.Time.WindowDays = cfg.windowDay
	in.Stat.RetDenomUSD = math.NaN() // usd_day 无资本分母口径（allocin 层恒等 1）
	venue, product, ok := strings.Cut(strings.TrimPrefix(key, "earn:"), ":")
	if !ok || venue == "" || product == "" {
		return in, fmt.Errorf("earn key 形不符 %q", key)
	}
	acct := venue + ":earn"
	rows, err := c.pool.Query(ctx, `SELECT (occurred_at AT TIME ZONE 'UTC')::date AS d,
		sum(amount)::float8 FROM fin_cashflow
		WHERE kind='interest' AND account_id=$1 AND ccy IN ('USDT','USD')
		  AND occurred_at > now() - make_interval(days=>$2)
		GROUP BY 1 ORDER BY 1`, acct, cfg.windowDay)
	if err != nil {
		return in, err
	}
	var xs []float64
	var days []string
	var first *time.Time
	wins := 0
	for rows.Next() {
		var d time.Time
		var v float64
		if err := rows.Scan(&d, &v); err != nil {
			rows.Close()
			return in, err
		}
		ds := d.UTC().Format("2006-01-02")
		days = append(days, ds)
		xs = append(xs, v)
		if v > 0 {
			wins++
		}
		if first == nil || d.Before(*first) {
			dd := d
			first = &dd
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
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
	in.Time.SurvivalDays, in.Time.RetireEvents = evlSurvival(first, now), 0
	in.Cost = evlNetCost(mean)
	return in, nil
}
