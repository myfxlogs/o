package escpost

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（工单#26108）——建面一次+每测定向清表。
// SeedRestore=ops_event 及其触发器派生面（ops_event_act 表/ops_precedent
// 判例簿——fin_0191/fin_0111 触发器群随 INSERT 波及）；NoTrigger=
// ops_event（sem_gate 拒写/act 派生等触发器群还原 INSERT 旁路，测试期
// 写径触发器照常全活）。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		SeedRestore: []string{
			"ops_precedent",
			"ops_event_act",
			"ops_event",
		},
		NoTrigger: []string{"ops_event", "ops_event_act"}, // act=工单#53449 直写禁闸触发器——种子还原 INSERT 须同旁路
	})
}
