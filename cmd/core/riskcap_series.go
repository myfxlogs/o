// riskcap_series.go —— 组合风险帽相关性输入段（工单O-54610）：
// 组件日权益序列→日权益变动 HPR（skill 硬纪律=权益变动口径禁价格
// 口径——静态质押仓例外如实标 mark：无交易权益变动=盯市变动）。
// 组件=launched bot∪cmc 账户∪okx 簿聚合∪trx 质押——扫表驱动
// 禁硬编码名单；数据不足对由 portcap.corrRows 标 insufficient。
package main

import (
	"context"
	"math"
	"sort"
	"time"
)

// botMeta bot 簇判定原料（inst+venue）。
type botMeta struct {
	inst, venue string
}

// rcpSeries 相关性组件日 HPR 序列装配——返回
// series[组件][YYYY-MM-DD]=hpr 与 compCluster[组件]=簇名。
// 单源读败→该源缺席（对数变少不虚构）；全源败→error 让位。
func (c coreService) rcpSeries(ctx context.Context, cfg rcpCfg) (map[string]map[string]float64,
	map[string]string, error) {
	series := map[string]map[string]float64{}
	clMap := map[string]string{}
	var firstErr error
	merge := func(name string, eq map[string]float64, cluster string) {
		hpr, ok := dailyHPR(eq)
		if !ok || len(hpr) < 2 {
			return // 序列太薄不产组件（对数不足由 corr 层如实显）
		}
		series[name] = hpr
		clMap[name] = cluster
	}
	// 网格 bot——逐日末快照 equity=investment+total_pnl。
	if eq, meta, err := c.rcpBotEquityDays(ctx, cfg); err == nil {
		for id, days := range eq {
			merge("bot:"+id, days, cfg.tax.Cluster(rcpBaseCoin(meta[id].inst), meta[id].venue))
		}
	} else {
		firstErr = err
	}
	// cmc 账户——逐日末 total_account_value。
	if eq, err := c.rcpCMCEquityDays(ctx, cfg); err == nil {
		for id, days := range eq {
			merge("cmc:"+id, days, cfg.tax.VenueCluster("cmc"))
		}
	} else if firstErr == nil {
		firstErr = err
	}
	// okx 簿聚合——md_equity_curve venue=okx ccy=USDT 日末权益。
	if eq, err := c.rcpOKXEquityDays(ctx, cfg); err == nil {
		merge("okx:book", eq, "okx_book")
	} else if firstErr == nil {
		firstErr = err
	}
	// trx 质押——静态数量×日 TRX 收盘（mark 口径：无交易权益
	// 变动=盯市价变，如实注）。
	if eq, err := c.rcpTRXEquityDays(ctx, cfg); err == nil && len(eq) > 0 {
		merge("trx:stake", eq, cfg.tax.Cluster("TRX", "tron"))
	}
	if len(series) == 0 {
		return nil, nil, firstErr
	}
	return series, clMap, nil
}

// dailyHPR 日权益序列→日变动 HPR——仅相邻历日配对（缺日断链
// 不跨 gap 虚构单日收益）；eq=day→equity。
func dailyHPR(eq map[string]float64) (map[string]float64, bool) {
	days := make([]string, 0, len(eq))
	for d := range eq {
		days = append(days, d)
	}
	sort.Strings(days)
	dayT := make([]time.Time, len(days))
	for i, d := range days {
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			return nil, false
		}
		dayT[i] = t
	}
	out := map[string]float64{}
	for i := 1; i < len(days); i++ {
		if dayT[i].Sub(dayT[i-1]) != 24*time.Hour {
			continue // 缺日不跨 gap——HPR 须相邻历日
		}
		prev, cur := eq[days[i-1]], eq[days[i]]
		if prev > 0 && !math.IsNaN(prev) && !math.IsNaN(cur) {
			out[days[i]] = cur/prev - 1
		}
	}
	return out, true
}

// rcpBotEquityDays bot 逐日末 equity=investment+total_pnl——
// 窗=corr.days+2（HPR 需前一日基线）。返回 eq[botID][day]=equity
// 与 meta[botID]={inst,venue}（簇判定原料）。
func (c coreService) rcpBotEquityDays(ctx context.Context, cfg rcpCfg) (map[string]map[string]float64,
	map[string]botMeta, error) {
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT ON (b.id, (e.ts AT TIME ZONE 'UTC')::date)
		b.id::text, b.inst_id, b.venue,
		(e.ts AT TIME ZONE 'UTC')::date::text,
		(e.investment + e.total_pnl)::float8
		FROM fin_bot_equity_snap e JOIN fin_bot_order b ON e.bot_id=b.id
		WHERE b.state='launched'
		  AND e.ts > now() - make_interval(days=>$1)
		ORDER BY b.id, (e.ts AT TIME ZONE 'UTC')::date, e.ts DESC`,
		cfg.corrDays+2)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	eq := map[string]map[string]float64{}
	meta := map[string]botMeta{}
	for rows.Next() {
		var id, instID, venue, d string
		var v *float64
		if err := rows.Scan(&id, &instID, &venue, &d, &v); err != nil {
			return nil, nil, err
		}
		meta[id] = botMeta{inst: instID, venue: venue}
		if v == nil {
			continue
		}
		if eq[id] == nil {
			eq[id] = map[string]float64{}
		}
		eq[id][d] = *v
	}
	return eq, meta, rows.Err()
}

// rcpCMCEquityDays cmc 账户逐日末 total_account_value。
func (c coreService) rcpCMCEquityDays(ctx context.Context, cfg rcpCfg) (map[string]map[string]float64, error) {
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT ON (s.account_id, d)
		s.account_id::text, d::text, s.total_account_value::float8
		FROM (SELECT account_id, (fetched_at AT TIME ZONE 'UTC')::date AS d,
			total_account_value, fetched_at
			FROM fin_cmc_account_summary
			WHERE fetched_at > now() - make_interval(days=>$1)) s
		ORDER BY s.account_id, d, s.fetched_at DESC`, cfg.corrDays+2)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]float64{}
	for rows.Next() {
		var id, d string
		var v *float64
		if err := rows.Scan(&id, &d, &v); err != nil {
			return nil, err
		}
		if v == nil {
			continue
		}
		if out[id] == nil {
			out[id] = map[string]float64{}
		}
		out[id][d] = *v
	}
	return out, rows.Err()
}

// rcpOKXEquityDays okx 簿聚合逐日末权益——hypertable time_bucket
// +last() 聚合（7.6M tick 行不落行传输）。
func (c coreService) rcpOKXEquityDays(ctx context.Context, cfg rcpCfg) (map[string]float64, error) {
	rows, err := c.pool.Query(ctx, `SELECT (time_bucket('1 day', ts AT TIME ZONE 'UTC'))::date::text,
		last(equity, ts)::float8
		FROM md_equity_curve
		WHERE venue='okx' AND ccy='USDT'
		  AND ts > now() - make_interval(days=>$1)
		GROUP BY 1 ORDER BY 1`, cfg.corrDays+2)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var d string
		var v float64
		if err := rows.Scan(&d, &v); err != nil {
			return nil, err
		}
		out[d] = v
	}
	return out, rows.Err()
}

// rcpTRXEquityDays trx 质押日权益=最新质押量×日 TRX 收盘——
// 数量取最新快照静态持有（质押变动低频；变动日 HPR 含数量跳变
// 如实反映权益变动——mark 口径注）。
func (c coreService) rcpTRXEquityDays(ctx context.Context, cfg rcpCfg) (map[string]float64, error) {
	var power *int64
	if err := c.pool.QueryRow(ctx, `SELECT tron_power FROM fin_trx_account
		ORDER BY fetched_at DESC LIMIT 1`).Scan(&power); err != nil || power == nil || *power <= 0 {
		return nil, err
	}
	qty := float64(*power) / 1e6
	px, err := c.rcpTRXDailyClose(ctx, cfg.corrDays+2)
	if err != nil {
		return nil, err
	}
	if len(px) == 0 {
		return map[string]float64{}, nil // 价序列缺席→空组件不虚构
	}
	out := map[string]float64{}
	for d, p := range px {
		out[d] = qty * p
	}
	return out, nil
}

// rcpTRXDailyClose TRX 日收盘——现货 TRX-USDT 优先，SWAP 兜底
// （无现货序列时才用 perp 价——两源不混日防口径漂移）。
func (c coreService) rcpTRXDailyClose(ctx context.Context, days int) (map[string]float64, error) {
	for _, inst := range []string{"TRX-USDT", "TRX-USDT-SWAP"} {
		rows, err := c.pool.Query(ctx, `SELECT (ts AT TIME ZONE 'UTC')::date::text, c::float8
			FROM md_klines WHERE venue='okx' AND bar='1D' AND confirm=true
			  AND inst_id=$1 AND ts > now() - make_interval(days=>$2)
			ORDER BY 1`, inst, days)
		if err != nil {
			return nil, err
		}
		out := map[string]float64{}
		for rows.Next() {
			var d string
			var v float64
			if err := rows.Scan(&d, &v); err != nil {
				rows.Close()
				return nil, err
			}
			out[d] = v
		}
		rows.Close()
		if len(out) > 0 {
			return out, rows.Err()
		}
	}
	return nil, nil
}
