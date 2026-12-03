// evladder_book.go —— 阶梯 shadow 证据 DB 读段（工单O-54608）：
// regime 日序列（md_klines 宇宙横切）+ strat/bot/earn 三源四维装配。
// 纯读无写无闸接——判读全归 evladder 纯函数。
package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"o/internal/platform/evstat"
	"o/internal/portfolio/evladder"
)

// evlRegimeDays 市场 regime 日序列——UTC 日→掩码。宇宙/公式同
// regime_beat（okx *-SWAP 1D 确认棒，14d 动量中位横切），逐日回拉：
// mom(d)=ln(c_d/c_{d-14})，中位>upMom→up、<dnMom→down、余 sideways。
// 窗=windowDay+21（14d 回看+余量）；读败返 error 让位不虚构。
func (c coreService) evlRegimeDays(ctx context.Context, cfg evladderCfg) (map[string]int, error) {
	rows, err := c.pool.Query(ctx, `WITH px AS (
		SELECT inst_id, (ts AT TIME ZONE 'UTC')::date AS d, c
		FROM md_klines
		WHERE venue='okx' AND bar='1D' AND confirm=true AND inst_id LIKE '%-SWAP'
		  AND ts > now() - interval '160 days'
	), m AS (
		SELECT p.d, ln(p.c / p0.c) AS mom
		FROM px p JOIN px p0 ON p0.inst_id=p.inst_id AND p0.d=p.d-14
	)
	SELECT d, percentile_cont(0.5) WITHIN GROUP (ORDER BY mom)
	FROM m WHERE d > (now() AT TIME ZONE 'UTC')::date - $1::int
	GROUP BY d`, cfg.windowDay+21)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var d time.Time
		var mom float64
		if err := rows.Scan(&d, &mom); err != nil {
			return nil, err
		}
		mask := evladder.RegimeSideways
		switch {
		case mom > cfg.upMom:
			mask = evladder.RegimeUp
		case mom < cfg.dnMom:
			mask = evladder.RegimeDown
		}
		out[d.UTC().Format("2006-01-02")] = mask
	}
	return out, rows.Err()
}

// evlStratEvidence strat:<template> 四维装配——统计复用 famedge 读面
// （纸簿 30d 日收益聚类+真簿 90d R 聚类），窗/时/成本补齐。
func (c coreService) evlStratEvidence(ctx context.Context, fam string,
	cfg evladderCfg, regimes map[string]int, now time.Time) (evladder.Input, error) {
	var in evladder.Input
	in.Time.WindowDays = cfg.windowDay
	in.Stat.RetDenomUSD = math.NaN()
	day0 := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	pStart := day0.AddDate(0, 0, -(famEdgePaperDays - 1))
	pEnd := day0.AddDate(0, 0, 1)
	stop := famEdgeStopFrac(c.cfg)

	paper, perr := c.famEdgePaper(ctx, fam, pStart, pEnd)
	real, rerr := c.famEdgeReal(ctx, fam, stop)
	if perr != nil {
		paper = nil
	}
	if rerr != nil {
		real = nil
	}
	if paper != nil {
		in.Stat.PaperDays = paper.nDays
		in.Stat.PaperNetUSD = paper.sumUSD
		in.Stat.RetDenomUSD = paper.denomUSD
	}
	in.Stat.MeanR, in.Stat.TStat, in.Stat.WilsonLB = math.NaN(), math.NaN(), math.NaN()
	if real != nil && real.closed > 0 {
		in.Stat.ClosedN = real.closed
		in.Stat.EntryDays = real.entryDays
		in.Stat.Wins = real.wins
		in.Stat.WilsonLB = real.winLB
		in.Stat.MeanR = real.meanR
		in.Stat.TStat = real.tR
		in.Stat.NeedN = real.needN
		in.Cost = evlNetCost(real.meanR)
	} else if paper != nil {
		in.Cost = evlNetCost(paper.mean)
	} else {
		in.Cost = evlNetCost(math.NaN())
	}

	// 窗覆盖+时间维——活跃日=窗内纸面 fill 日∪仓位开/平日。
	days, err := c.evlStratActiveDays(ctx, fam, cfg.windowDay)
	if err != nil {
		return in, err
	}
	in.Window.RegimeMask, in.Window.ActiveDays = evlActiveMask(days, regimes)
	surv, dead, err := c.evlStratTime(ctx, fam, now)
	if err != nil {
		return in, err
	}
	in.Time.SurvivalDays, in.Time.RetireEvents = surv, dead
	return in, nil
}

// evlStratActiveDays 窗内有证据日（纸面 fill 日∪窗内仓位开/平日并集）。
func (c coreService) evlStratActiveDays(ctx context.Context, fam string, days int) ([]string, error) {
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT d::text FROM (
		SELECT (f.ts AT TIME ZONE 'UTC')::date AS d
		FROM fin_paper_fill f JOIN fin_strategy s ON f.strategy_id=s.id
		WHERE s.template_ref=$1 AND f.ts > now() - make_interval(days=>$2)
		UNION
		SELECT (p.opened_at AT TIME ZONE 'UTC')::date
		FROM fin_position p JOIN fin_strategy s ON p.strategy_ref=s.id
		WHERE s.template_ref=$1
		  AND p.opened_at > now() - make_interval(days=>$2)
		UNION
		SELECT (p.closed_at AT TIME ZONE 'UTC')::date
		FROM fin_position p JOIN fin_strategy s ON p.strategy_ref=s.id
		WHERE s.template_ref=$1 AND p.closed_at IS NOT NULL
		  AND p.closed_at > now() - make_interval(days=>$2)
	) x`, fam, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err == nil {
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

// evlStratTime 时间维——族龄=全史首个策略 created_at（含 retired——
// 族生于首仓非当前存活集）；RetireEvents=退役 transition 计数
// （臂死过=证据打折原料，判读归 evladder）。
func (c coreService) evlStratTime(ctx context.Context, fam string, now time.Time) (int, int, error) {
	var first *time.Time
	if err := c.pool.QueryRow(ctx, `SELECT min(created_at) FROM fin_strategy
		WHERE template_ref=$1 AND template_ref NOT LIKE 'simdrill%'`, fam).
		Scan(&first); err != nil {
		return 0, 0, err
	}
	var dead int
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy_transition t
		JOIN fin_strategy s ON t.strategy_id=s.id
		WHERE s.template_ref=$1 AND t.to_state='retired'
		  AND s.template_ref NOT LIKE 'simdrill%'`, fam).Scan(&dead); err != nil {
		return 0, 0, err
	}
	return evlSurvival(first, now), dead, nil
}

// evlBotDay bot 逐日末快照行（equity_snap 每 bot 每 UTC 日最末一条）。
type evlBotDay struct {
	botID  int64
	day    string
	tpnl   float64 // total_pnl 累计（venue 口径已含费/资费抵扣=成本后）
	invest float64
}

// evlBotEvidence bot:<venue>:<inst> 四维装配——日 pnl=Σbot 当日末
// total_pnl−前日末（首日=0 不虚构基线）；日收益=Σpnl÷Σ在册投资。
// 统计维=日收益聚类（同纸簿口径——依赖性按日聚类处理）。
func (c coreService) evlBotEvidence(ctx context.Context, key string,
	cfg evladderCfg, regimes map[string]int, now time.Time) (evladder.Input, error) {
	var in evladder.Input
	in.Time.WindowDays = cfg.windowDay
	in.Stat.RetDenomUSD = math.NaN()
	venue, inst, ok := strings.Cut(strings.TrimPrefix(key, "bot:"), ":")
	if !ok || venue == "" || inst == "" {
		return in, fmt.Errorf("bot key 形不符 %q", key)
	}
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT ON (b.id, (e.ts AT TIME ZONE 'UTC')::date)
		b.id, (e.ts AT TIME ZONE 'UTC')::date::text, e.total_pnl::float8,
		e.investment::float8
		FROM fin_bot_equity_snap e JOIN fin_bot_order b ON e.bot_id=b.id
		WHERE b.venue=$1 AND b.inst_id=$2 AND b.state='launched'
		  AND e.ts > now() - make_interval(days=>$3)
		ORDER BY b.id, (e.ts AT TIME ZONE 'UTC')::date, e.ts DESC`,
		venue, inst, cfg.windowDay+1)
	if err != nil {
		return in, err
	}
	perBot := map[int64]map[string]evlBotDay{}
	for rows.Next() {
		var d evlBotDay
		if err := rows.Scan(&d.botID, &d.day, &d.tpnl, &d.invest); err != nil {
			rows.Close()
			return in, err
		}
		if perBot[d.botID] == nil {
			perBot[d.botID] = map[string]evlBotDay{}
		}
		perBot[d.botID][d.day] = d
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	// 逐 bot 日序差分→族日 pnl/在册投资（收益=Σpnl÷Σinvest 加权——
	// 禁各 bot 收益率直接相加虚构族收益）。
	pnlUSD := map[string]float64{}
	invest := map[string]float64{}
	var days []string
	for _, m := range perBot {
		var ds []string
		for d := range m {
			ds = append(ds, d)
		}
		sort.Strings(ds)
		prev := math.NaN()
		for _, d := range ds {
			cur := m[d]
			if !math.IsNaN(prev) {
				pnlUSD[d] += cur.tpnl - prev
				invest[d] += cur.invest
			}
			prev = cur.tpnl
		}
		days = append(days, ds...)
	}
	uniq := map[string]bool{}
	for _, d := range days {
		uniq[d] = true
	}
	active := make([]string, 0, len(uniq))
	for d := range uniq {
		active = append(active, d)
	}
	sort.Strings(active)

	xs := make([]float64, 0, len(pnlUSD))
	wins := 0
	var sumUSD, denSum float64
	for _, d := range active {
		if inv, ok := invest[d]; ok && inv > 0 {
			r := pnlUSD[d] / inv
			xs = append(xs, r)
			sumUSD += pnlUSD[d]
			denSum += inv // ret_day 分母=样本日Σ在册投资（与 xs 同批日）
			if r > 0 {
				wins++
			}
		}
	}
	if len(xs) > 0 {
		in.Stat.RetDenomUSD = denSum / float64(len(xs))
	}
	n, mean, sd, t, _, _ := evstat.ClusterStat(xs)
	in.Stat.ClosedN, in.Stat.EntryDays, in.Stat.Wins = n, n, wins
	in.Stat.MeanR, in.Stat.TStat, in.Stat.PaperNetUSD = mean, t, sumUSD
	if n > 1 {
		in.Stat.WilsonLB = evstat.BinomLB(wins, n, 1.645)
		in.Stat.NeedN = evstat.NeedN(mean, sd, 1.645)
	} else {
		in.Stat.WilsonLB, in.Stat.NeedN = math.NaN(), -1
	}
	in.Window.RegimeMask, in.Window.ActiveDays = evlActiveMask(active, regimes)

	// 时间维——族龄=min(launched_at)；RetireEvents=同 venue+inst 停 Bot 计数。
	var first *time.Time
	var dead int
	if err := c.pool.QueryRow(ctx, `SELECT min(launched_at) FROM fin_bot_order
		WHERE venue=$1 AND inst_id=$2`, venue, inst).Scan(&first); err != nil {
		return in, err
	}
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM fin_bot_order
		WHERE venue=$1 AND inst_id=$2 AND state<>'launched'`, venue, inst).
		Scan(&dead); err != nil {
		return in, err
	}
	in.Time.SurvivalDays, in.Time.RetireEvents = evlSurvival(first, now), dead
	in.Cost = evlNetCost(mean)
	return in, nil
}
