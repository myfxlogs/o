package hunger

import (
	"context"
	"os"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 审计/法证对拍 RED：孤儿仓探针必须读 fin_position.state FSM 权威态。
// fin_0218 钦定 state='orphaned' 是 execution 断腿后对账发现的探针可见态；
// trigger_verdict 是平仓 postmortem 判词轴，开仓中的孤儿仓永远等不到该判词。
func TestAuditCanaryOrphanReadsFSMState(t *testing.T) {
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for _, tbl := range []string{"fin_position", "fin_execution"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+tbl); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		for _, tbl := range []string{"fin_position", "fin_execution"} {
			_, _ = pool.Exec(ctx, "DELETE FROM "+tbl)
		}
	}()

	var eid, pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('ORPH-USDT-SWAP',50,'failed') RETURNING id`).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd)
		VALUES($1,'ORPH-USDT-SWAP',50) RETURNING id`, eid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_position SET state='orphaned' WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}

	var cl *canaryClaim
	for i := range canaryClaims {
		if canaryClaims[i].id == "orphanpos" {
			cl = &canaryClaims[i]
			break
		}
	}
	if cl == nil {
		t.Fatal("orphanpos canary claim 缺席")
	}
	var n int
	if err := pool.QueryRow(ctx, cl.verifySQL).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("orphanpos 核实查询命中=%d（期望 1——state='orphaned' 是 FSM 权威孤儿态，trigger_verdict 轴对开仓孤儿结构性失明）", n)
	}
}
