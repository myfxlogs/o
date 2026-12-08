package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-70780 接线桩测两件：replayLoop 逐拍调 ReplayOrders（独立 24h 日级
// 慢拍槽+拉起即首拍=部署即回放当前窗）；败径隔离（假败→tick 正常返
// +升件自报行落 LIFECYCLE-REPLAY+同窗 24h 去重——minerTick 同构）。

// TestReplayLoopFirstTickOnStartAndEveryBeat 拉起即首拍（部署即回放
// 30d 窗非干等一日——minerLoop 首挖同例）；ticker 拍逐拍续跑；ctx 退
// 即净退。
func TestReplayLoopFirstTickOnStartAndEveryBeat(t *testing.T) {
	stub := &stubSensor{}
	r := &Runner{sensor: stub}
	old := replayBeatEvery
	replayBeatEvery = 5 * time.Millisecond // 测试面覆写（生产值票面钦定不动）
	defer func() { replayBeatEvery = old }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { r.replayLoop(ctx); close(done) }()
	deadline := time.After(2 * time.Second) // sched-exempt-ok 桩测期界等待（测试面拍锚非生产调度）
	for stub.replays.Load() < 3 {
		select {
		case <-deadline:
			t.Fatalf("ReplayOrders 未逐拍连调（含拉起首拍）: n=%d", stub.replays.Load())
		case <-time.After(10 * time.Millisecond): // sched-exempt-ok 桩测期界等待（测试面拍锚非生产调度）
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second): // sched-exempt-ok 桩测期界等待（净退界非生产调度）
		t.Fatal("replayLoop 未随 ctx 净退")
	}
}

// TestReplayTickFailIsolatedSelfReported 败径隔离：ReplayOrders 假败→
// tick 正常返+升件自报行落（写败/LIFECYCLE-REPLAY）+同窗 24h 去重。
func TestReplayTickFailIsolatedSelfReported(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	stub := &stubSensor{replayErr: errors.New("假败——扫窗读败")}
	r := &Runner{pool: pool, sensor: stub}
	r.replayTick(ctx)
	const esc = `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='LIFECYCLE-REPLAY' AND note LIKE 'replaytick 败%'`
	var n int
	if err := pool.QueryRow(ctx, esc).Scan(&n); err != nil || n != 1 {
		t.Fatalf("自报行缺: n=%d err=%v", n, err)
	}
	r.replayTick(ctx) // 同窗再败——去重不暴
	if err := pool.QueryRow(ctx, esc).Scan(&n); err != nil || n != 1 {
		t.Fatalf("同窗去重失效: n=%d err=%v", n, err)
	}
}
