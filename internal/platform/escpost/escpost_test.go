package escpost

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
)

func countEsc(t *testing.T, ctx context.Context, pool *pgxpool.Pool, scope string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='升件' AND esc_scope=$1`,
		scope).Scan(&n); err != nil {
		t.Fatalf("count esc: %v", err)
	}
	return n
}

// TestInsertLandsNoTicket 无开工单在案→落行，esc_class/esc_scope 落列。
func TestInsertLandsNoTicket(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	ins, err := Insert(ctx, pool, "对账", "escpost-t1", "note-x", 0)
	if err != nil || !ins {
		t.Fatalf("Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t1"); n != 1 {
		t.Fatalf("esc rows=%d want 1", n)
	}
	var class, scope string
	if err := pool.QueryRow(ctx,
		`SELECT esc_class,esc_scope FROM ops_event WHERE event='升件' AND esc_scope='escpost-t1'`,
	).Scan(&class, &scope); err != nil || class != "对账" || scope != "escpost-t1" {
		t.Fatalf("row class=%q scope=%q err=%v", class, scope, err)
	}
}

// TestInsertTicketSuppressed 开工单在案（期限内未销未挂起）→抑；
// 销案（处置行 act='close'）后→放行落行。
func TestInsertTicketSuppressed(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	var tid int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','工单','','工单# escpost-t2 工单 期限=24h') RETURNING id`,
	).Scan(&tid); err != nil {
		t.Fatalf("ticket row: %v", err)
	}
	// scope 锚进工单 note——票抑正则 scope=<scope> 边界命中。
	if _, err := pool.Exec(ctx,
		`UPDATE ops_event SET note=note||' scope=escpost-t2' WHERE id=$1`, tid); err != nil {
		t.Fatalf("scope 注记: %v", err)
	}
	ins, err := Insert(ctx, pool, "对账", "escpost-t2", "n", 0)
	if err != nil || ins {
		t.Fatalf("suppressed Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t2"); n != 0 {
		t.Fatalf("suppressed 仍落行 n=%d", n)
	}
	// 销案：处置行 rel=工单 id、note 含「工单#<id> 销——」（fin_0209
	// close 词位=工单#<rel> 后 ≤2 空格内 销案|已销|销票|销[——：:，,+$]|
	// 销$|裁定落+销——「验收销」中缀不入词位）→ act='close'。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','处置','', $1)`,
		fmt.Sprintf("工单#%d 销——验收过", tid)); err != nil {
		t.Fatalf("close row: %v", err)
	}
	ins, err = Insert(ctx, pool, "对账", "escpost-t2", "n2", 0)
	if err != nil || !ins {
		t.Fatalf("post-close Insert: ins=%v err=%v", ins, err)
	}
}

// TestInsertDedupWindowSameClassScope 窗内未销同 class+scope→去重抑；
// 销案引证行（升件#<id>）落后→重升放行。
func TestInsertDedupWindowSameClassScope(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	ins, err := Insert(ctx, pool, "对账", "escpost-t3", "n", time.Hour)
	if err != nil || !ins {
		t.Fatalf("first Insert: ins=%v err=%v", ins, err)
	}
	var eid int64
	if err := pool.QueryRow(ctx,
		`SELECT id FROM ops_event WHERE event='升件' AND esc_scope='escpost-t3' ORDER BY id DESC LIMIT 1`,
	).Scan(&eid); err != nil {
		t.Fatalf("esc id: %v", err)
	}
	ins, err = Insert(ctx, pool, "对账", "escpost-t3", "n2", time.Hour)
	if err != nil || ins {
		t.Fatalf("dedup Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t3"); n != 1 {
		t.Fatalf("dedup 后行数=%d want 1", n)
	}
	// 销案引证：note 含「升件#<id>」→该升件转已销→新差=新事证可重升。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','处置','', $1)`,
		fmt.Sprintf("升件#%d 销——账实差定性豁免", eid)); err != nil {
		t.Fatalf("resolution row: %v", err)
	}
	ins, err = Insert(ctx, pool, "对账", "escpost-t3", "n3", time.Hour)
	if err != nil || !ins {
		t.Fatalf("post-resolution Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t3"); n != 2 {
		t.Fatalf("重升后行数=%d want 2", n)
	}
}

// TestUndamagedExistsOtherClass异 class 不互抑——去重键=class+scope 双等值。
func TestUndamagedExistsOtherClass(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if _, err := Insert(ctx, pool, "死刑", "escpost-t4", "n", time.Hour); err != nil {
		t.Fatalf("死刑 Insert: %v", err)
	}
	ins, err := Insert(ctx, pool, "对账", "escpost-t4", "n2", time.Hour)
	if err != nil || !ins {
		t.Fatalf("异class Insert: ins=%v err=%v", ins, err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='升件' AND esc_scope='escpost-t4'`,
	).Scan(&n); err != nil || n != 2 {
		t.Fatalf("行数=%d want 2 err=%v", n, err)
	}
}
