package newsguard

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（escpost 同配方——emit 径过 escpost.Insert
// 写 ops_event+ops_triage_event 路由，黑天鹅已见键落 probe_info）。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		SeedRestore: []string{
			"ops_precedent",
			"ops_event_act",
			"ops_event",
			"probe_info",
		},
		NoTrigger: []string{"ops_event", "ops_event_act"},
		Reset:     []string{"probe_info"},
	})
}
