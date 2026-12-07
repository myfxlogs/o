package ledger

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（工单O-70260 per-test setup 税根治）——建面
// 一次+每测 Pool 定向清表代替逐测随机 schema+fin 全链迁移重施。
// SeedRestore 全量列（子→父序，清表两相位内部处理）：写面并集=包直写
// 表+fin 族 FK 邻表（order_leg/position→execution、cashflow/venue_
// position→account、risk_token→risk_decision、transition/paper_fill→
// strategy、proposal→opp_eval）+ops_event 触发器波及表（act/precedent/
// decision/headless/esc_valence/surface_lifecycle/active_set/data_
// retention）。app_config 键册由共享径自动快照复位，不入列。
// NoTrigger=ops_event 族——sem_gate 拒写/act pkey/chain 改写等触发器
// 群，种子还原 INSERT 须旁路（同 earn/guard 先例）。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		SeedRestore: []string{
			"fin_order_leg",
			"fin_position",
			"fin_execution",
			"fin_cashflow",
			"fin_data_retention",
			"fin_risk_token",
			"fin_risk_decision",
			"fin_strategy_transition",
			"fin_paper_fill",
			"fin_strategy",
			"fin_venue_position",
			"fin_venue_bill",
			"fin_external_position",
			"fin_manual_recon",
			"fin_account",
			"fin_active_set",
			"fin_holding",
			"fin_known_residual",
			"fin_econ_lesson",
			"fin_ledger_snapshot", // snapshot-audit-ok：测试清表登记非决策域现况读——run.go/report.go 既有合法读写面在案
			"fin_transit_intent",
			"fin_guard_close",
			"ops_event_act",
			"ops_precedent",
			"ops_decision",
			"ops_headless",
			"ops_esc_valence",
			"fin_surface_lifecycle",
			"md_account_events",
			"md_mark_index",
			"md_ticks",
			"md_tick_scan",
			"ops_event",
		},
		NoTrigger: []string{"ops_event", "ops_event_act"},
	})
}
