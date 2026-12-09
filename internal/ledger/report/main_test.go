package report

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（工单O-70260 per-test setup 税根治）——建面
// 一次+每测 Pool 定向清表代替逐测随机 schema+fin 全链迁移重施。
// SeedRestore 全量列（子→父序）：写面并集=包直写表+fin 族 FK 邻表
// （order_leg/position→execution、cashflow/venue_position→account、
// risk_token→risk_decision、transition/paper_fill/proposal→strategy/
// opp_eval 邻）+触发器波及表（cashflow→account/data_retention、
// position/strategy→active_set、ops_event 触发器群全谱——escpost/
// writefail 等共享写径会落 ops_event 族）。app_config 键册自动快照
// 复位不入列。NoTrigger=ops_event 族（同 earn/guard 先例）。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		SeedRestore: []string{
			"fin_order_leg",
			"fin_position",
			"fin_proposal",
			"fin_opp_eval",
			"fin_execution",
			"fin_cashflow",
			"fin_data_retention",
			"fin_risk_token",
			"fin_risk_decision",
			"fin_strategy_transition",
			"fin_paper_fill",
			"fin_strategy",
			"fin_venue_position",
			"fin_account",
			"fin_active_set",
			"fin_holding",
			"fin_push_ledger",
			"fin_report",
			"md_equity_curve",
			"md_macro_event",
			"md_macro_event_ts",
			"ops_event_act",
			"ops_precedent",
			"ops_decision",
			"ops_headless",
			"ops_esc_valence",
			"fin_surface_lifecycle",
			"ops_event",
		},
		NoTrigger: []string{"ops_event", "ops_event_act"},
	})
}
