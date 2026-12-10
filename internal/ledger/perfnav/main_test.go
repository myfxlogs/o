package perfnav

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		Reset:   []string{"fin_perf_nav_input", "fin_perf_nav_attribution"},
		// epoch 种子表走 SeedRestore——基线行保、测试行清（strike/flow
		// 有迁移种子子行，禁 Reset 全清）。NoTrigger=append-only/
		// official 禁删+input 防改写触发器面——清表 DELETE 相须旁路
		// （A2 迁移闸+fin_0395 input GUC 闸同律）。
		SeedRestore: []string{"fin_perf_nav_baseline", "fin_perf_nav_strike", "fin_perf_nav_flow"},
		NoTrigger: []string{"fin_perf_nav_baseline", "fin_perf_nav_strike",
			"fin_perf_nav_flow", "fin_perf_nav_input"},
	})
}
