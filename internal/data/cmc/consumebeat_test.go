// consumebeat_test.go —— O-54609 消费龄心跳锚:量表行每拍落/超龄腿升件断流
// 类/24h 同窗幂等/空仓表龄段载行(空仓vs断供可分判式)+纯函数龄语义。
package cmc

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func beatPool(t *testing.T) (context.Context, *pgxpool.Pool, *pgstore.Store) {
	t.Helper()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(context.Background(), pool, "fin"); err != nil {
		t.Fatal(err)
	}
	return context.Background(), pool, pgstore.NewStore(pool)
}

func escRows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ops_event WHERE event IN ('升件','候票','观测') AND ticket='cmc_consume_age'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 龄语义纯锚:OK 打点归龄、未打点腿自创建起计。
func TestConsumeBeatAges(t *testing.T) {
	b := NewConsumeBeat(time.Minute)
	t0 := time.Now()
	b.startAt = t0
	b.now = func() time.Time { return t0 }
	if d := b.age("prices", t0); d != 0 {
		t.Fatalf("未打点腿龄应=0: %v", d)
	}
	b.OK("prices")
	if d := b.age("prices", t0.Add(5*time.Minute)); d != 5*time.Minute {
		t.Fatalf("打点腿龄应=5m: %v", d)
	}
	if d := b.age("account", t0.Add(5*time.Minute)); d != 5*time.Minute {
		t.Fatalf("未打点腿龄应自创建起=5m: %v", d)
	}
}

// 量表行每拍落+腿龄超阈升件+同窗幂等不重升+OK 恢复即停升。
func TestConsumeBeatEscalation(t *testing.T) {
	ctx, pool, _ := beatPool(t)
	b := NewConsumeBeat(10 * time.Minute)
	now := time.Now()
	b.now = func() time.Time { return now }
	b.OK("prices")
	b.OK("account")
	b.OK("history")

	b.Beat(ctx, pool, nil)
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='量表' AND ticket='cmc_consume_age'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("心跳量表行应落1: n=%d err=%v", n, err)
	}
	if escRows(t, pool) != 0 {
		t.Fatal("全腿鲜活不应升件")
	}

	// history 腿停 20min>阈 10m→升件1行;同拍 prices/account 仍鲜不升。
	now = now.Add(20 * time.Minute)
	b.OK("prices")
	b.OK("account")
	b.Beat(ctx, pool, nil)
	if n := escRows(t, pool); n != 1 {
		t.Fatalf("history 超龄应升件1行: %d", n)
	}
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event IN ('升件','候票','观测') AND ticket='cmc_consume_age'`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "history") || !strings.Contains(note, "龄超阈") {
		t.Fatalf("升件 note 应载腿名+超阈: %q", note)
	}
	// 同窗再拍不重升。
	b.Beat(ctx, pool, nil)
	if n := escRows(t, pool); n != 1 {
		t.Fatalf("24h 同窗幂等应仍1行: %d", n)
	}
	// history 恢复 OK;再推 20min——prices/account 自此超龄各升1行,history 仍鲜。
	b.OK("history")
	now = now.Add(20 * time.Minute)
	b.Beat(ctx, pool, nil)
	if n := escRows(t, pool); n != 3 {
		t.Fatalf("prices/account 超龄应各升1行(共3): %d", n)
	}
}

// 量表 note 载仓表龄段——空仓vs断供可分判式的落账锚（54609 病灶直对）。
func TestConsumeBeatNoteCarriesTableAge(t *testing.T) {
	ctx, pool, s := beatPool(t)
	old := time.Now().Add(-72 * time.Hour)
	if err := s.InsertCMCPositions(ctx, 1, []pgstore.CMCPosition{{
		InstrumentID: "X-AFQUL", Direction: "Sell", Quantity: 0, FetchedAt: old,
	}}); err != nil {
		t.Fatal(err)
	}
	b := NewConsumeBeat(time.Minute)
	b.now = time.Now
	b.OK("prices")
	b.OK("account")
	b.OK("history")
	b.Beat(ctx, pool, nil)
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='量表' AND ticket='cmc_consume_age'
		 ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "仓表龄=71h") && !strings.Contains(note, "仓表龄=72h") {
		t.Fatalf("量表行应载仓表龄(≈72h): %q", note)
	}
	if !strings.Contains(note, "ws_type6=ws_off") {
		t.Fatalf("ws=nil 应注 ws_off: %q", note)
	}
}
