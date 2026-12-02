// evalgate_beat_test.go —— O-54603 扫描活性脉搏桩测：SameFingerprint
// 单点闸节流上报 md_eval_beat（活性真信号面）；节流窗内去重、
// BeatPool 缺席=脉搏面关闭指纹闸语义不受影响。
package evalgate

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func beatSetup(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx, pool := setup(t)
	old := BeatInterval
	BeatInterval = time.Millisecond // 桩测放开节流（逐案独立 template 亦隔离）
	t.Cleanup(func() {
		BeatInterval = old
		SetBeatPool(nil)
		beatLast = sync.Map{}
	})
	return ctx, pool
}

func TestBeatReporting(t *testing.T) {
	ctx, pool := beatSetup(t)
	const tmpl = "beat-test-tmpl"
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM md_eval_beat WHERE template=$1", tmpl) }()
	SetBeatPool(pool)

	// 无历史行→走 INSERT 径——脉搏仍报（臂在评估=活性与判词变迁正交）。
	if _, same, err := SameFingerprint(ctx, pool, "BEAT-1", tmpl, "long_perp", "proposed", 0.1); err != nil || same {
		t.Fatalf("首调: same=%v err=%v", same, err)
	}
	var ts time.Time
	var n int64
	if err := pool.QueryRow(ctx, `SELECT last_scan_ts,beat_n FROM md_eval_beat WHERE template=$1`, tmpl).Scan(&ts, &n); err != nil {
		t.Fatalf("脉搏行缺: %v", err)
	}
	if time.Since(ts) > time.Minute || n != 1 {
		t.Fatalf("脉搏行异常 ts=%v n=%d", ts, n)
	}

	// 同指纹二调（跳 INSERT 径）——脉搏仍报（活性≠产出）。
	insertEval(t, ctx, pool, "BEAT-1", tmpl, "long_perp", "proposed", 0.1)
	if _, same, err := SameFingerprint(ctx, pool, "BEAT-1", tmpl, "long_perp", "proposed", 0.1); err != nil || !same {
		t.Fatalf("二调: same=%v err=%v", same, err)
	}
	if err := pool.QueryRow(ctx, `SELECT beat_n FROM md_eval_beat WHERE template=$1`, tmpl).Scan(&n); err != nil || n != 2 {
		t.Fatalf("beat_n 应=2（两调两报）: n=%d err=%v", n, err)
	}
}

func TestBeatThrottle(t *testing.T) {
	ctx, pool := beatSetup(t)
	const tmpl = "beat-throttle-tmpl"
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM md_eval_beat WHERE template=$1", tmpl) }()
	SetBeatPool(pool)
	BeatInterval = time.Hour // 窗内节流

	for i := 0; i < 3; i++ {
		SameFingerprint(ctx, pool, "BEAT-T", tmpl, "long_perp", "rejected", 0.1)
	}
	var n int64
	if err := pool.QueryRow(ctx, `SELECT beat_n FROM md_eval_beat WHERE template=$1`, tmpl).Scan(&n); err != nil || n != 1 {
		t.Fatalf("节流窗内应只报一次: n=%d err=%v", n, err)
	}
}

func TestBeatPoolAbsent(t *testing.T) {
	ctx, pool := beatSetup(t)
	SetBeatPool(nil) // 脉搏面关闭——指纹闸语义不受影响
	if _, _, err := SameFingerprint(ctx, pool, "BEAT-N", "beat-nop", "long_perp", "rejected", 0.1); err != nil {
		t.Fatalf("BeatPool 缺席不应炸指纹闸: %v", err)
	}
}
