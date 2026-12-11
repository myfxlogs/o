package ledger

import (
	"context"
	"os"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 审计/法证对拍 RED：fin_cashflow_domain 对名册外 venue 必须 fail-closed。
// fin_venue_roster 是 venue 唯一真源；名册外/拼写错 venue 落进 arb_operating
// 会把异域钱静默吸进基金口径。
func TestAuditCashflowDomainUnrosteredVenueFailClosed(t *testing.T) {
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM fin_cashflow"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM fin_cashflow") }()

	const venue = "audit_unrostered"
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
		VALUES('fee',$1,'USDT',-1,910001,'audit_test',$2)`, venue, time.Now()); err != nil {
		t.Fatal(err)
	}
	var domain string
	if err := pool.QueryRow(ctx, `SELECT domain FROM fin_cashflow_domain WHERE venue=$1`, venue).Scan(&domain); err != nil {
		t.Fatal(err)
	}
	if domain == "arb_operating" || domain == "arb_capital" {
		t.Fatalf("名册外 venue=%s 被域视图吸入基金口径 domain=%s——fin_venue_roster 真源失防，异域/错拼钱静默混入 arb_*", venue, domain)
	}
}
