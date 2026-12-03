package main

import (
	"bufio"
	"context"
	"os"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-60490 生产帧回放（一次性取证——prod notes 经 EVL_PROD_NOTES 注入）。
func TestEvlAcceptProdReplay(t *testing.T) {
	path := os.Getenv("EVL_PROD_NOTES")
	if path == "" {
		t.Skip("EVL_PROD_NOTES 未设")
	}
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `DELETE FROM ops_event WHERE ticket='evidence_ladder'`)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var notes []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if sc.Text() != "" {
			notes = append(notes, sc.Text()) // 文件新→旧
		}
	}
	// 倒序插入→id 序=旧→新（ORDER BY id DESC 还原新→旧）。
	for i := len(notes) - 1; i >= 0; i-- {
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('探测席','量表','evidence_ladder',$1)`, notes[i]); err != nil {
			t.Fatal(err)
		}
	}
	svc := coreService{pool: pool}
	svc.evlAcceptBeat(ctx)
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='evl_accept' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	t.Logf("PROD 回放审计帧:\n%s", note)
}
