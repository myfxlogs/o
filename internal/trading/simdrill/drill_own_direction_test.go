// drill_own_direction_test.go —— O-71010/audit-1207 RED 毕业常规测试：
// 单策略方向演习必须按 strategyRef 本体方向钻，不得被同 inst/template
// 的最新异向行偷换（回归锚——修复已落 drill.go Run 型事实带 direction）。
package simdrill

import (
	"context"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
	"o/internal/trading/simvenue"
)

// 正确语义：Drill.Run(strategyRef) 的凭据证明的是该策略本身的方向腿。
// 同键异向 probe/paper 并存时，long_perp 目标必须开 buy 腿；若实现按
// inst+template 最新行取方向，本测试会红（目标 long 被演成 short sell）。
func TestAuditDirectionDrillUsesTargetStrategyDirection(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`DELETE FROM fin_guard_close WHERE position_id IN
		   (SELECT id FROM fin_position WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE template_ref IN ('dir_perp_mom','simdrill')))`,
		`DELETE FROM fin_cashflow WHERE position_ref IN
		   (SELECT id FROM fin_position WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE template_ref IN ('dir_perp_mom','simdrill')))`,
		`DELETE FROM fin_position WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE template_ref IN ('dir_perp_mom','simdrill'))`,
		`DELETE FROM fin_order_leg WHERE execution_id IN
		   (SELECT id FROM fin_execution WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE template_ref IN ('dir_perp_mom','simdrill')))`,
		`DELETE FROM fin_execution WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE template_ref IN ('dir_perp_mom','simdrill'))`,
		`DELETE FROM fin_exec_drill WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE template_ref IN ('dir_perp_mom','simdrill'))`,
		"DELETE FROM fin_strategy WHERE template_ref IN ('dir_perp_mom','simdrill')",
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range map[string]string{
		"invest.lifecycle.live_switch": "true",
		"exec.hedge_band_bps":          "20",
		"guard.flip_bps":               "5", "guard.max_hold_hours": "72",
		"guard.retry_max_attempts": "3", "guard.retry_backoff_seconds": "0",
		"guard.dir_loss_budget_pct": "0.10",
		"risk.kill_switch":          "false", "risk.max_notional_usd": "500",
		"risk.max_venue_pct": "0.35", "risk.max_exposure_usd": "1000",
		"risk.token_ttl_seconds": "30",
		"risk.max_dd_30d":        "0.03", "risk.dd_window_days": "30",
		"risk.dir.loss_budget_pct": "0.10", "risk.dir.trade_loss_pct": "0.005",
		"risk.dir.max_notional_pct": "0.20", "lifecycle.dir.stop_frac": "0.15"} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'sim','CORE-USDT-SWAP',0.0125)
		ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`); err != nil {
		t.Fatal(err)
	}
	var targetID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		VALUES('CORE-USDT-SWAP','dir_perp_mom','probe',30,'okx','long_perp') RETURNING id`).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	// 同 inst/template 的更新异向行——生产上多 probe/paper 并存合法；
	// 它不得改变 targetID 本体应被演习的方向。
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		VALUES('CORE-USDT-SWAP','dir_perp_mom','probe',30,'okx','short_perp')`); err != nil {
		t.Fatal(err)
	}
	gate := risk.NewGate(pool, cfg).
		WithEquity(func(context.Context, string) (float64, error) { return 1000, nil })
	venue := simvenue.New().
		WithInstrument(simvenue.Instrument{InstID: "CORE-USDT-SWAP", InstType: "SWAP",
			LotSz: 0.01, MinSz: 0.01, TickSz: 0.0001, CtVal: 100, CtValCcy: "CORE",
			TakerFee: 0.0005, Px: 0.0125}).
		WithBalance("USDT", 1000)
	d := &Drill{Pool: pool, Cfg: cfg, Gate: gate, Venue: venue}
	res, err := d.Run(ctx, targetID)
	if err != nil {
		t.Fatalf("演习机械败: %v", err)
	}
	if res.Verdict != "pass" {
		t.Fatalf("单腿全径应绿: verdict=%s detail=%s", res.Verdict, res.Detail)
	}
	var side string
	if err := pool.QueryRow(ctx,
		`SELECT side FROM fin_order_leg WHERE execution_id=$1`, res.OpenExecID).Scan(&side); err != nil {
		t.Fatal(err)
	}
	if side != "buy" {
		t.Fatalf("目标策略 long_perp 应演 buy 腿，实际 side=%s（方向被同键最新行偷换）", side)
	}

	// 对称案：short_perp 目标 + 更新 long 异向行——必须演 sell 腿。
	// dedupe(venue,inst,direction,template) WHERE state<>'retired'——
	// 前案同向行先退役让位（两案复用同 inst/template 反向对）。
	if _, err := pool.Exec(ctx,
		`UPDATE fin_strategy SET state='retired' WHERE template_ref='dir_perp_mom'
		 AND inst_id='CORE-USDT-SWAP' AND state<>'retired'`); err != nil {
		t.Fatal(err)
	}
	var shortID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		VALUES('CORE-USDT-SWAP','dir_perp_mom','probe',30,'okx','short_perp') RETURNING id`).Scan(&shortID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		VALUES('CORE-USDT-SWAP','dir_perp_mom','probe',30,'okx','long_perp')`); err != nil {
		t.Fatal(err)
	}
	res2, err := d.Run(ctx, shortID)
	if err != nil {
		t.Fatalf("演习机械败: %v", err)
	}
	if res2.Verdict != "pass" {
		t.Fatalf("单腿全径应绿: verdict=%s detail=%s", res2.Verdict, res2.Detail)
	}
	if err := pool.QueryRow(ctx,
		`SELECT side FROM fin_order_leg WHERE execution_id=$1`, res2.OpenExecID).Scan(&side); err != nil {
		t.Fatal(err)
	}
	if side != "sell" {
		t.Fatalf("目标策略 short_perp 应演 sell 腿，实际 side=%s（方向被同键最新行偷换）", side)
	}
}
