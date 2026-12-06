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

// O-70070 锚桩：ExpansionPaused 三态——键缺=fail-open false/
// true=抑发/false=放行;键在册值翻转语义精确。
func TestExpansionPausedTriState(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM app_config WHERE key='venue.expansion.paused'")
	if ExpansionPaused(ctx, pool) {
		t.Fatal("键缺应fail-open false")
	}
	_, err := pool.Exec(ctx, "INSERT INTO app_config(key,value) VALUES('venue.expansion.paused','true')")
	if err != nil {
		t.Fatal(err)
	}
	if !ExpansionPaused(ctx, pool) {
		t.Fatal("true应抑发")
	}
	if _, err := pool.Exec(ctx, "UPDATE app_config SET value='false' WHERE key='venue.expansion.paused'"); err != nil {
		t.Fatal(err)
	}
	if ExpansionPaused(ctx, pool) {
		t.Fatal("false应放行")
	}
	_, _ = pool.Exec(ctx, "DELETE FROM app_config WHERE key='venue.expansion.paused'")
}

// O-70070 锚桩②：近拒反哺+抑制说明行。rejected<30d=抑发；更新的 fulfilled
// 行=解禁；>30d=重评放行。Note 24h 同 venue 幂等一行。
func TestExpansionCredentialSuppressedFeedback(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES('venue.expansion.paused','false')
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	venue := "supp70070"
	if sup, _ := ExpansionCredentialSuppressed(ctx, pool, venue); sup {
		t.Fatal("无 rejected 行不应抑制")
	}
	if err := Request(ctx, pool, "credential", venue, "venue-credential", `{"ask":"请供凭据"}`); err != nil {
		t.Fatal(err)
	}
	var gapID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM fin_condition_gap
		WHERE kind='credential' AND venue=$1 AND surface='venue-credential' AND state='pending'`, venue).Scan(&gapID); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(ctx, pool, gapID, "rejected", "业主暂不扩"); err != nil {
		t.Fatal(err)
	}
	sup, reason := ExpansionCredentialSuppressed(ctx, pool, venue)
	if !sup || !strings.Contains(reason, "rejected<30d") {
		t.Fatalf("近拒应抑制并携因: sup=%v reason=%q", sup, reason)
	}
	for i := 0; i < 2; i++ {
		if err := NoteExpansionSuppression(ctx, pool, venue, "test", reason); err != nil {
			t.Fatal(err)
		}
	}
	var notes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='条件抑制' AND note LIKE 'venue=`+venue+` %'`).Scan(&notes); err != nil || notes != 1 {
		t.Fatalf("抑制说明行应24h幂等一行: n=%d err=%v", notes, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_condition_gap(kind,venue,surface,state,resolved_at,resolve_note)
		VALUES('credential',$1,'venue-credential','fulfilled',now(),'凭据已供')`, venue); err != nil {
		t.Fatal(err)
	}
	if sup, _ := ExpansionCredentialSuppressed(ctx, pool, venue); sup {
		t.Fatal("更新 fulfilled 行后应解禁")
	}
	oldVenue := "supp70070old"
	if _, err := pool.Exec(ctx, `INSERT INTO fin_condition_gap(kind,venue,surface,state,resolved_at,resolve_note)
		VALUES('credential',$1,'venue-credential','rejected',now()-interval '31 days','旧拒')`, oldVenue); err != nil {
		t.Fatal(err)
	}
	if sup, _ := ExpansionCredentialSuppressed(ctx, pool, oldVenue); sup {
		t.Fatal("31d 前旧拒应出抑制窗放行重评")
	}
}
