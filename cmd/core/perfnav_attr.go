// perfnav_attr.go —— O-100003 B6 attribution 产出面：official
// strike 落账后产 portfolio 维度归因行（spec§6——至少 portfolio
// 维；strategy/risk_unit/net_group「有数据时必须产出」——腿面
// 无策略/风险单元映射数据源，net_group PnL 分解需 price/qty
// effect 上游估计未接线，本面显式只产 portfolio 不虚构维度）。
//
// WealthPnL=net(t)−net(t−1)−Σ外部注资(subscription−redemption)；
// OwnerIntervention=Σowner_intervention_adjustment；残差最后落
// （AssembleAttribution 单源——已知分量全零时 residual=wealth，
// 诚实「全未解释」面不虚分）。SATS hedge net_group 聚合=上游
// estimate 面未接线前不产——spec「有数据时」前提不满足。
package main

import (
	"context"
	"fmt"
	"math/big"
	"time"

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
	a := perfnav.AssembleAttribution(navDate, perfnav.AttrDimPortfolio, "",
		perfnav.AttributionInput{
			WealthPnL:         wealthPnL,
			OwnerIntervention: ownerInt,
		})
	_ = perfnav.WriteAttribution(ctx, c.pool, a)
}
