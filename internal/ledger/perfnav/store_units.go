package perfnav

// store_units.go —— 份额存量读面（O-100003 B1 接线）：collector
// 装配 StrikeRequest.UnitsOutstanding 与 official 对账同源
// （baseline.units+Σ生效flow.units_delta——生效窗机读定义与
// verifyOfficialBasis 一致：(baseline.nav_date, navDate]，
// 左开右闭）。LatestBaselineByStatus=按态取最新基准版本键
// （shadow strike 引 shadow 基准、official 引 official 基准——
// official 缺席=空回包不猜）。

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OutstandingUnits 截至 navDate 的份额存量=baseline.units_outstanding
// +Σ生效 flow.units_delta。baselineID 不在册=err（消费面不得静默
// 按零份额——份额断裂=错 NAV 比值）。
func OutstandingUnits(ctx context.Context, pool *pgxpool.Pool,
	baselineID string, navDate time.Time) (*big.Rat, error) {
	var bNavDate time.Time
	var bUnits any
	err := pool.QueryRow(ctx,
		`SELECT nav_date, units_outstanding FROM fin_perf_nav_baseline
		 WHERE baseline_id=$1`, baselineID).Scan(&bNavDate, &bUnits)
	if err != nil {
		return nil, fmt.Errorf("perfnav: units baseline %q: %w", baselineID, err)
	}
	nd := navDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	var flowSum string
	err = pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(units_delta),0)::text FROM fin_perf_nav_flow
		 WHERE nav_date > $1::date AND nav_date <= $2::date`,
		bNavDate.Format("2006-01-02"), nd).Scan(&flowSum)
	if err != nil {
		return nil, fmt.Errorf("perfnav: units flow sum: %w", err)
	}
	bUnitsR, err := numRat(bUnits)
	if err != nil {
		return nil, fmt.Errorf("perfnav: units baseline units: %w", err)
	}
	flowR, err := numRat(flowSum)
	if err != nil {
		return nil, fmt.Errorf("perfnav: units flow units: %w", err)
	}
	return new(big.Rat).Add(bUnitsR, flowR), nil
}

// LatestBaselineByStatus 指定态最新基准行（created_at DESC——append-
// only 序即版本序；nil,nil=该态尚无基准——official 未批前恒 nil，
// 消费面据此产 rejected_incomplete 不得自造基准）。
func LatestBaselineByStatus(ctx context.Context, pool *pgxpool.Pool,
	status BaselineStatus) (*BaselineRow, error) {
	return scanBaseline(pool.QueryRow(ctx,
		`SELECT baseline_id, nav_date, kind, status, capital_base_usd,
		 units_outstanding, nav_per_unit, restates_baseline_id,
		 evidence, created_at FROM fin_perf_nav_baseline
		 WHERE status=$1 ORDER BY created_at DESC LIMIT 1`,
		string(status)))
}
