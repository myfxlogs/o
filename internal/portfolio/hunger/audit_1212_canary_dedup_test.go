package hunger

import (
	"context"
	"os"
	"testing"
)

// 审计/饥饿感知 RED：命题核实为真的真升件与雷件同受 dedup 契约约束。
// canaryEsc 注释钦定「同 scope+tag 未销升件在案即抑」——病灶持续存在时
// 第二拍必须抑制重复真升件，否则 6h 拍会按拍刷屏。
func TestAuditCanaryRealClaimDedupPersists(t *testing.T) {
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1；修复侧须补 env-free 常驻孪生锚")
	}
	s, pool := canaryFixture(t)
	ctx := context.Background()
	canaryClaims = []canaryClaim{{
		id:        "dedupprobe",
		note:      "账疑：桩命题 ref=%s",
		verifySQL: `SELECT 1`,
		realScope: "audit_canary_real_dedup",
	}}
	for i := 0; i < 2; i++ {
		if err := s.ProbeAuditCanary(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='audit_canary_real_dedup'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("真升件 dedup 失效：两拍产出 %d 行（期望 1——同 scope+tag 未销即抑）", n)
	}
}
