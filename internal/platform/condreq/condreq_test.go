// condreq_test.go —— T-0177 桩锚：Request upsert 语义（pending 撞=刷新非重行）
// +Resolve 结案径；O-46775：新 pending 行同事务落 Act 条件请求榜行
// （event='条件请求'+note 引 fin_condition_gap#id），刷新不重榜。
package condreq

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestRequestUpsertResolve(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM fin_condition_gap WHERE venue='cmc'")
	_, _ = pool.Exec(ctx, `DELETE FROM ops_event WHERE event='条件请求' AND note LIKE 'fin_condition_gap#%'`)
	if err := Request(ctx, pool, "credential", "cmc", "cmc.email", `{"a":1}`); err != nil {
		t.Fatal(err)
	}
	if err := Request(ctx, pool, "credential", "cmc", "cmc.email", `{"a":2}`); err != nil {
		t.Fatal(err)
	}
	var cnt int
	var id int64
	_ = pool.QueryRow(ctx, `SELECT count(*),max(id) FROM fin_condition_gap
		WHERE venue='cmc' AND kind='credential' AND state='pending'`).Scan(&cnt, &id)
	if cnt != 1 {
		t.Fatalf("pending 同键应单行: %d", cnt)
	}
	// O-46775：两次 Request=一次新行一次刷新——榜行只落一条且引链 gap id。
	var boardN int
	var note string
	_ = pool.QueryRow(ctx, `SELECT count(*),max(note) FROM ops_event
		WHERE event='条件请求' AND note LIKE 'fin_condition_gap#%'`).Scan(&boardN, &note)
	if boardN != 1 {
		t.Fatalf("新 pending 只应落一条榜行（刷新不重榜）: %d", boardN)
	}
	if !strings.Contains(note, "fin_condition_gap#"+strconv.FormatInt(id, 10)) {
		t.Fatalf("榜行 note 应引 fin_condition_gap#%d: %s", id, note)
	}
	if err := Resolve(ctx, pool, id, "fulfilled", "凭据已供"); err != nil {
		t.Fatal(err)
	}
	var st string
	_ = pool.QueryRow(ctx, "SELECT state FROM fin_condition_gap WHERE id=$1", id).Scan(&st)
	if st != "fulfilled" {
		t.Fatalf("resolve 应 fulfilled: %s", st)
	}
}

func TestRequestTxAtomic(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM fin_condition_gap WHERE venue='txv'")
	_, _ = pool.Exec(ctx, `DELETE FROM ops_event WHERE event='条件请求' AND note LIKE 'fin_condition_gap#%'`)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := RequestTx(ctx, tx, "permission", "txv", "tx-surface", `{"ask":"请批"}`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var gapN, boardN int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_condition_gap
		WHERE venue='txv' AND surface='tx-surface' AND kind='permission' AND state='pending'`).Scan(&gapN)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM ops_event e
		WHERE e.event='条件请求' AND e.note LIKE 'fin_condition_gap#%'
		  AND e.note LIKE '%请批%'`).Scan(&boardN)
	if gapN != 1 || boardN != 1 {
		t.Fatalf("RequestTx 应 gap+榜行各一（got gap=%d board=%d）", gapN, boardN)
	}
}
