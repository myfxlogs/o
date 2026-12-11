package disposal

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（O-100015 阈值闸测试面）——写面并集=
// fin_asset_book 册行/ops_event 裁决行/fin_execution+leg+position
// 派生面；FK 邻表与 funding 先例同列保底。ops_event 触发器波及
// →NoTrigger 旁路。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		Reset:   []string{"fin_asset_book"},
		SeedRestore: []string{
			"fin_order_leg",
			"fin_position",
			"fin_execution",
			"fin_cashflow",
			"fin_risk_token",
			"fin_risk_decision",
			"fin_strategy_transition",
			"fin_paper_fill",
			"fin_strategy",
			"fin_venue_position",
			"fin_account",
			"fin_active_set",
			"fin_venue_roster",
			"fin_venue_bill",
			"fin_partner_payable",
			"fin_perf_nav_strike",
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
