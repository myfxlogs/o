package hunger

import (
	"context"
	"testing"
	"time"
)

// 工单#54473 audit-hunger-depblind-newkey-grace 验收钉（audit/1202-hunger RED 亲证）：
// 腿族新入集键首见即判盲=结构性假阳（键龄秒级零 tick——订阅→采集→桥投影
// 全链分钟级，KB probe-new-key-startup-race 同构；coverage 已有 15min 宽限
// 而 depblind 漏修）。修后：宽限内不判+宽限过仍盲照报不误。
func TestAuditDepblindLegNewKeyGrace(t *testing.T) {
	s, pool := depFixture(t)
	ctx := context.Background()
	seedDepStrategy(t, pool, "BTC-USDT", "funding-hedge", "live")
	seedDepScan(t, pool, 0) // 粗扫臂活——隔离 scan 哨兵噪声只验腿族
	// 腿键 BTC-USDT 零 tick（新入集键——产者尚未有行）。
	if err := s.ProbeDeps(ctx); err != nil {
		t.Fatalf("probe1: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='依赖对失明' AND note LIKE '%key=leg:BTC-USDT %'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("新入集键宽限内判盲=假阳（键龄秒级）——失明行 n=%d 期 0", n)
	}
	// 宽限过仍零产=照报不误（判据本体零动）：钟推 16min 重拍。
	base := time.Now()
	s.now = func() time.Time { return base.Add(16 * time.Minute) }
	if err := s.ProbeDeps(ctx); err != nil {
		t.Fatalf("probe2: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='依赖对失明' AND note LIKE '%key=leg:BTC-USDT %'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("宽限过仍盲应照报——失明行 n=%d 期 1", n)
	}
	// 键离集复入重计宽限：册面语义钉（策略退役→键离集→册除名）。
	// （本钉只验主径——离集重计由实现注记担保，不测。）
}
