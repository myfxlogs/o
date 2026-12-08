// sessionprobe_test.go —— O-70740 会话活性探针桩测：unary 探活连败
// 判死收尸（profitErr 真因+cancel 双发）；单拍瞬断恢复不炸会话；
// ctx 取消自退不误报。
package mt5

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/rejects"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func newProbeCollector(t *testing.T, everySec float64) *Collector {
	t.Helper()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(context.Background(), pool, "md"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO app_config(key,value) VALUES('mt5.sess_probe_every',$1)
		 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`,
		fmtFloat64(everySec)); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return &Collector{pool: pool, cfg: cfg,
		rej: rejects.New("mt5", "test")}
}

func fmtFloat64(f float64) string { return strconv.FormatFloat(f, 'f', 3, 64) }

// 案①连败判死：probe 恒败→2 拍阈内 cancel+profitErr 探针真因。
func TestLivenessProbeKillsOnConsecutiveFails(t *testing.T) {
	c := newProbeCollector(t, 0.02) // 20ms 拍距
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	probe := func(context.Context) error {
		calls.Add(1)
		return errors.New("conn reset by peer")
	}
	profitErr := make(chan error, 2)
	killed := make(chan struct{})
	innerCancel := func() { close(killed); cancel() }
	go c.livenessLoop(ctx, probe, "xmglobal", profitErr, innerCancel)
	select {
	case err := <-profitErr:
		if !strings.Contains(err.Error(), "活性探针连败") {
			t.Fatalf("profitErr 真因应为探针连败判词 got %v", err)
		}
	case <-time.After(3 * time.Second): // sched-exempt-ok 桩测判死等待上界（非生产调度原语）
		t.Fatal("连败未在阈内判死")
	}
	select {
	case <-killed:
	case <-time.After(time.Second): // sched-exempt-ok 桩测等待上界
		t.Fatal("cancel 未随判死触发")
	}
	if calls.Load() < 2 {
		t.Fatalf("连败拍数不足判词失真: %d", calls.Load())
	}
}

// 案②瞬断恢复不炸：败-成-败-成 交替→永不判死（fails 归零语义）。
func TestLivenessProbeSingleFailRecovers(t *testing.T) {
	c := newProbeCollector(t, 0.02)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	probe := func(context.Context) error {
		n := calls.Add(1)
		if n%2 == 1 {
			return errors.New("transient")
		}
		return nil
	}
	profitErr := make(chan error, 2)
	go c.livenessLoop(ctx, probe, "xmglobal", profitErr, cancel)
	time.Sleep(200 * time.Millisecond) // sched-exempt-ok 桩测等待窗（判死阈内多拍交替）
	select {
	case err := <-profitErr:
		t.Fatalf("交替瞬断不应判死 got %v", err)
	default:
	}
	if calls.Load() < 6 {
		t.Fatalf("拍数异常: %d", calls.Load())
	}
}

// 案③会话死自退：ctx 预取消→探针零调用即退（不误报不空跑）。
func TestLivenessProbeExitsOnSessionDeath(t *testing.T) {
	c := newProbeCollector(t, 0.02)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var calls atomic.Int32
	probe := func(context.Context) error { calls.Add(1); return nil }
	profitErr := make(chan error, 2)
	done := make(chan struct{})
	go func() {
		c.livenessLoop(ctx, probe, "xmglobal", profitErr, cancel)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second): // sched-exempt-ok 桩测等待上界
		t.Fatal("ctx 死后 livenessLoop 未自退")
	}
	if calls.Load() != 0 {
		t.Fatalf("死后仍探针调用: %d", calls.Load())
	}
}
