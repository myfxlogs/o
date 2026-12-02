package riskcap

import (
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestMain 包级共享 schema（lifecycle 同形）——写面=ops_event 量表行+
// md_equity_curve NAV+app_config 测试域键（键册快照复位自动化）。
func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains:     []string{"fin"},
		Migrate:     pgstore.Migrate,
		SeedRestore: []string{"ops_event", "md_equity_curve"},
		NoTrigger:   []string{"ops_event"},
	})
}
