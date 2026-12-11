// perfnav_attr.go —— O-100003 B6 attribution 产出面：official
// strike 落账后产 portfolio+net_group 维度归因行（spec§6——
// 至少 portfolio 维；SATS hedge 按 net_group 聚合；strategy/
// risk_unit 无数据源不产不虚构）。
//
// WealthPnL=net(t)−net(t−1)−Σ外部注资(subscription−redemption)；
// OwnerIntervention=Σowner_intervention_adjustment；残差最后落
// （AssembleAttribution 单源——已知分量全零时 residual=wealth，
// 诚实「全未解释」面不虚分）。net_group 维=两期 official 腿
// 组净值变动分解（组行 wealth_pnl 合计=portfolio 对账）；
// price/qty/realized/fees/funding 上游 estimate 面未接线
// 各组 residual 全额吸收——不虚分。
package main

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/perfnav"
)

// perfnavReportBeat B6 report 面——spec§6 六指标分列+capital_scope
// 四态计数落 ops_event 量表行（gaugeDue 指纹节流——值变即报，
// 同纹 6h 一报）。latest strike=official 优先否则最新任意态
// （rejected 行同样列示 missing 面——诚实不空帧）。
func (c coreService) perfnavReportBeat(ctx context.Context) {
	var nd time.Time
	var st string
	err := c.pool.QueryRow(ctx, `SELECT nav_date, state
		FROM fin_perf_nav_strike ORDER BY nav_date DESC,
			CASE WHEN state='official' THEN 0 ELSE 1 END LIMIT 1`).Scan(&nd, &st)
	if err != nil {
		return // 无 strike 行=面未启让位
	}
	ndStr := nd.Format("2006-01-02")
	var npu, ot, md, uv, uai any
	var missN, unresN, legsN int
	var sc [4]int // active/retired/excluded/pending 腿计数
	err = c.pool.QueryRow(ctx, `SELECT nav_per_unit, owner_total_assets_usd,
		managed_deployable_capital_usd, unresolved_valuation_usd,
		unresolved_accrued_income_usd,
		COALESCE(jsonb_array_length(missing_legs),0),
		COALESCE(jsonb_array_length(unresolved_items),0)
		FROM fin_perf_nav_strike WHERE nav_date=$1`, ndStr).
		Scan(&npu, &ot, &md, &uv, &uai, &missN, &unresN)
	if err != nil {
		return
	}
	if err := c.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE scope_state='active'),
		count(*) FILTER (WHERE scope_state='retired'),
		count(*) FILTER (WHERE scope_state='excluded'),
		count(*) FILTER (WHERE scope_state='pending')
		FROM fin_perf_nav_input WHERE nav_date=$1`, ndStr).
		Scan(&sc[0], &sc[1], &sc[2], &sc[3]); err != nil {
		return
	}
	_ = c.pool.QueryRow(ctx, `SELECT count(*) FROM fin_perf_nav_input
		WHERE nav_date=$1`, ndStr).Scan(&legsN)
	fp := fmt.Sprintf("%s|%s|%v|%v", ndStr, st, npu, ot)
	if !gaugeDue(ctx, c, "perfnav_report", fp, 6*time.Hour) {
		return
	}
	note := fmt.Sprintf("v=%s perfnav report: nav=%s state=%s perf_nav=%v owner_total=%v managed_dep=%v unres_val=%v unres_accr=%v scope[a/r/e/p]=%d/%d/%d/%d legs=%d miss=%d unres=%d",
		fp, ndStr, st, ratD(npu), ratD(ot), ratD(md), ratD(uv), ratD(uai),
		sc[0], sc[1], sc[2], sc[3], legsN, missN, unresN)
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('o-core','量表','O-100003',$1)`, note)
}

// ratD numeric→展示串（nil→"—"不虚计）。
func ratD(v any) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%v", v)
}

// perfnavWriteAttribution official strike 后归因落账——幂等
// （WriteAttribution UPSERT (nav_date,dim_type,dim_key)）。
// 前序 official 缺席=财富变动无基线不产行（诚实缺不估）。
func (c coreService) perfnavWriteAttribution(ctx context.Context, navDate time.Time) {
	nd := navDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	cur, err := perfnav.GetStrike(ctx, c.pool, navDate)
	if err != nil || cur == nil || cur.State != perfnav.StrikeOfficial ||
		cur.TotalNetAssetsUSD == nil {
		return
	}
	// 前序 official——财富变动分母。
	var prevND time.Time
	var prevNetStr string
	err = c.pool.QueryRow(ctx, `SELECT nav_date, total_net_assets_usd::text
		FROM fin_perf_nav_strike
		WHERE state='official' AND nav_date<$1
		ORDER BY nav_date DESC LIMIT 1`, nd).Scan(&prevND, &prevNetStr)
	if err != nil {
		return // 无前序 official=基线缺不产归因
	}
	prevNet, perr := perfnav.ParseRat(prevNetStr)
	if perr != nil || prevNet == nil {
		return
	}
	// 窗内资金流——(prevNav, curNav] 同 B3 生效窗口径。
	frows, err := c.pool.Query(ctx, `SELECT flow_type, amount_usd::text
		FROM fin_perf_nav_flow WHERE nav_date>$1 AND nav_date<=$2`,
		prevND.Format("2006-01-02"), nd)
	if err != nil {
		return
	}
	defer frows.Close()
	extCapital := new(big.Rat) // subscription−redemption 外部注资
	ownerInt := new(big.Rat)   // owner 手动交易盈亏分量
	for frows.Next() {
		var ft, amtStr string
		if frows.Scan(&ft, &amtStr) != nil {
			continue
		}
		amt, aerr := perfnav.ParseRat(amtStr)
		if aerr != nil || amt == nil {
			continue
		}
		switch perfnav.FlowType(ft) {
		case perfnav.FlowSubscription:
			extCapital.Add(extCapital, amt)
		case perfnav.FlowRedemption:
			extCapital.Sub(extCapital, amt)
		case perfnav.FlowOwnerAdjust:
			ownerInt.Add(ownerInt, amt)
		}
	}
	wealthChange := new(big.Rat).Sub(cur.TotalNetAssetsUSD, prevNet)
	wealthPnL := new(big.Rat).Sub(wealthChange, extCapital)
	// scope_transfer 探测（增补② CTO a 径）——面A腿身份计费态
	// 翻转+面B余额族净流入，按 net_group 桶分解；err 只记 WARN
	// 不阻归因（探测面缺席=分量零残差吸收诚实不虚构）。
	stTotal, stByGroup, stErr := c.perfnavScopeTransfer(ctx,
		prevND, navDate.UTC().Truncate(24*time.Hour), extCapital)
	if stErr != nil {
		log.Printf("WARN: perfnav scope_transfer 探测败 nav=%s: %v",
			nd, stErr)
		stTotal, stByGroup = new(big.Rat), map[string]*big.Rat{}
	}
	a := perfnav.AssembleAttribution(navDate, perfnav.AttrDimPortfolio, "",
		perfnav.AttributionInput{
			WealthPnL:         wealthPnL,
			OwnerIntervention: ownerInt,
			ScopeTransfer:     stTotal,
		})
	_ = perfnav.WriteAttribution(ctx, c.pool, a)

	// net_group 维——spec§6「SATS hedge 按 net_group 聚合」（strategy/
	// risk_unit 无数据源不产）。wealth_pnl_g=Δ(组内 net_counted 腿
	// asset−liability 值)；账户级现金流（subscription/redemption/
	// owner_adjust）无组归属全额落 ungrouped 桶——Σ行 wealth_pnl
	// =portfolio wealth_pnl 对账成立，不分摊虚构。scope_transfer
	// 按探测器同桶分解（面B全落 ungrouped——余额族腿天然无组）。
	groups, gerr := perfnavGroupDeltas(ctx, c.pool,
		prevND.Format("2006-01-02"), nd)
	if gerr != nil {
		return
	}
	for _, g := range groups {
		in := perfnav.AttributionInput{
			WealthPnL:     g.delta,
			ScopeTransfer: stByGroup[g.key],
		}
		if g.ungrouped {
			in.WealthPnL = new(big.Rat).Sub(g.delta, extCapital)
			in.OwnerIntervention = ownerInt
		}
		_ = perfnav.WriteAttribution(ctx, c.pool,
			perfnav.AssembleAttribution(navDate,
				perfnav.AttrDimNetGroup, g.key, in))
	}
}

// perfnavGroupDelta 单组归因输入——ungrouped=无 net_group 腿桶
// （dim_key='(ungrouped)' 显式行，保证组行合计对账可审）。
type perfnavGroupDelta struct {
	key       string
	delta     *big.Rat
	ungrouped bool
}

// perfnavGroupDeltas 两期 official 腿按 net_group 分组的净值
// 变动——计费口径同 strike（net_counted∧scope_state='active'，
// 与 WriteStrike TotalNetAssetsUSD 对账成立）；组在 t 出现
// t−1 缺席=全额新组值；反向=全额消亡。
func perfnavGroupDeltas(ctx context.Context, pool *pgxpool.Pool,
	prevND, curND string) ([]perfnavGroupDelta, error) {
	rows, err := pool.Query(ctx, `SELECT
		COALESCE(NULLIF(net_group,''),'(ungrouped)') g,
		nav_date::date::text, sum(asset_value_usd::numeric
			- liability_value_usd::numeric)::text net
		FROM fin_perf_nav_input
		WHERE nav_date IN ($1,$2) AND net_counted
			AND scope_state='active'
		GROUP BY 1, 2`, prevND, curND)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type pair struct{ prev, cur *big.Rat }
	m := map[string]*pair{}
	for rows.Next() {
		var g, nds string
		var netStr string
		if rows.Scan(&g, &nds, &netStr) != nil {
			continue
		}
		v, perr := perfnav.ParseRat(netStr)
		if perr != nil || v == nil {
			continue
		}
		p := m[g]
		if p == nil {
			p = &pair{}
			m[g] = p
		}
		if nds == curND {
			p.cur = v
		} else {
			p.prev = v
		}
	}
	out := make([]perfnavGroupDelta, 0, len(m))
	for g, p := range m {
		d := new(big.Rat)
		if p.cur != nil {
			d.Add(d, p.cur)
		}
		if p.prev != nil {
			d.Sub(d, p.prev)
		}
		out = append(out, perfnavGroupDelta{
			key: g, delta: d, ungrouped: g == "(ungrouped)"})
	}
	return out, rows.Err()
}
