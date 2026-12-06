package holding

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（工单O-70260 per-test setup 税根治）——建面
// 一次+每测 Pool 定向清表代替逐测随机 schema+fin 全链迁移重施。
// 写面=fin_holding 单表（sync.go INSERT/UPDATE/DELETE 全谱在案）；
// ops_event 触发器群全谱列防共享写径（escpost/writefail）间接落账
// 跨测渗漏。app_config 键册自动快照复位不入列。
// NoTrigger=ops_event 族（同 earn/guard 先例）。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		SeedRestore: []string{
			"fin_holding",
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
