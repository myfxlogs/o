package report

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 审计/法证对拍 RED：周报 strategy_net 必须读 fin_pnl_net 正向归因策略桶。
// 无归因损益行只是 unattributed 显形位，不得被报表改名成策略收益。
func TestAuditStrategyNetUsesPnlNetAttribution(t *testing.T) {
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

	var sid, eid, pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		VALUES('AUDIT-USDT-SWAP','audit_strategy','live',100) RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'AUDIT-USDT-SWAP',100,'open') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
		VALUES($1,$2,'AUDIT-USDT-SWAP',100) RETURNING id`, eid, sid).Scan(&pid); err != nil {
		t.Fatal(err)
	}

	b := Bounds{
		Start: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
	}
	at := b.Start.Add(24 * time.Hour)
	rows := []struct {
		amt float64
		pos *int64
		ref int64
	}{
		{-1, &pid, 900001}, // 仓链可归策略：fin_pnl_net 应收
		{-40, nil, 900002}, // 无归因行：unattributed 显形，不得冒充策略净产
	}
	for _, r := range rows {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at)
			VALUES('fee','okx','USDT',$1,$2,$3,'audit_test',$4)`, r.amt, r.pos, r.ref, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := Gen(ctx, pool, "weekly", b, nil); err != nil {
		t.Fatal(err)
	}

	var got, want float64
	if err := pool.QueryRow(ctx, `SELECT (metrics->>'strategy_net')::float8 FROM fin_report
		WHERE period='weekly' AND period_start=$1`, b.Start).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0)::float8 FROM fin_pnl_net
		WHERE occurred_at>=$1 AND occurred_at<$2`, b.Start, b.End).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("strategy_net=%v 必须等于 fin_pnl_net 策略桶=%v（无归因行不得冒充策略收益）", got, want)
	}
}
