package probeinfo

import (
	"context"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestMain(m *testing.M) {
	testutil.ShareMain(m, testutil.ShareSpec{
		Domains: []string{"fin"},
		Migrate: pgstore.Migrate,
		Reset:   []string{"probe_info"},
	})
}

// TestRecordSeenPruneRoundtrip —— Record 首写赢幂等（同键二写不双行
// 不刷新 ts）+Seen 窗内键集+Prune 过期清三段全链。
func TestRecordSeenPruneRoundtrip(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	if err := Record(ctx, pool, "新闻", "新闻/feed/a1", "n1"); err != nil {
		t.Fatalf("Record: %v", err)
	}
	// 同键重写=幂等不双行
	if err := Record(ctx, pool, "新闻", "新闻/feed/a1", "n1-dup"); err != nil {
		t.Fatalf("Record dup: %v", err)
	}
	if err := Record(ctx, pool, "事件历", "事件历/FOMC/f1/pre", "n2"); err != nil {
		t.Fatalf("Record2: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM probe_info`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows=%d want 2 err=%v", n, err)
	}
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM probe_info WHERE src='新闻' AND skey='新闻/feed/a1'`).Scan(&note); err != nil || note != "n1" {
		t.Fatalf("首写赢破 note=%q err=%v", note, err)
	}

	seen, err := Seen(ctx, pool, "新闻", 24*time.Hour)
	if err != nil {
		t.Fatalf("Seen: %v", err)
	}
	if !seen["新闻/feed/a1"] || seen["事件历/FOMC/f1/pre"] || len(seen) != 1 {
		t.Fatalf("Seen 集错: %v", seen)
	}
	seen2, err := Seen(ctx, pool, "事件历", 24*time.Hour)
	if err != nil || !seen2["事件历/FOMC/f1/pre"] {
		t.Fatalf("Seen2: %v err=%v", seen2, err)
	}

	// 过期行清——ts 拨回保留窗外，Prune 后该键消失他键存活
	if _, err := pool.Exec(ctx,
		`UPDATE probe_info SET ts=now()-interval '61 days' WHERE src='新闻'`); err != nil {
		t.Fatalf("backdate: %v", err)
	}
	Prune(ctx, pool, "新闻")
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM probe_info WHERE src='新闻'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("Prune 后新闻行=%d want 0 err=%v", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM probe_info WHERE src='事件历'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("Prune 误伤事件历行=%d want 1 err=%v", n, err)
	}
}
