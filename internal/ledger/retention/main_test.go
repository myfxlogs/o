package retention

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（工单O-70260 per-test setup 税根治）——建面
// 一次+每测 Pool 定向清表代替逐测随机 schema+md/fin 双链迁移重施
// （序同测试：md 先 fin 后）。
// SeedRestore 全量列（子→父序）：写面并集=包直写表（active_set/
// data_retention/forward_check/strategy/sub_request/mark_index/
// ticks）+fin 族 FK 邻表（transition/paper_fill→strategy）+触发器
// 波及表（strategy→active_set、ops_event 触发器群全谱——共享写径
// escpost/writefail 会落 ops_event 族）。md 链种子（opp_template/
// capability_surface/data_retention 补种等）随双域快照一并基线化。
// app_config 键册自动快照复位不入列。NoTrigger=ops_event 族。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"md", "fin"},
		Migrate: pgstore.Migrate,
		SeedRestore: []string{
			"fin_strategy_transition",
			"fin_paper_fill",
			"fin_strategy",
			"fin_active_set",
			"fin_data_retention",
			"fin_forward_check",
			"fin_sub_request",
			"md_mark_index",
			"md_ticks",
			"md_tick_scan",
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
