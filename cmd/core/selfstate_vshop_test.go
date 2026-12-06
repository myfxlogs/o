// selfstate_vshop_test.go —— O-70110 件⑤ 验证车间段桩测
// （check_all_run 行聚合/利用率分母/排队龄峰末/零行档/车道数
// 钳制/指纹桶/ note 解析）——从 selfstate_beat_test.go 拆出
// （棘轮基线 >300 行只许缩不许长）。
package main

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// —— O-70110 件⑤ 验证车间段桩测（check_all_run 行聚合/利用率分母
//   N槽/排队龄峰末/零行档/车道数钳制/指纹桶）——

func checkAllRunSeed(t *testing.T, ctx context.Context, pool *pgxpool.Pool, note, age string) {
	t.Helper()
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('跑席','量表','check_all_run',$1,now()-$2::interval)`, note, age); err != nil {
		t.Fatalf("check_all_run 桩: %v", err)
	}
}

// ①note 解析——k=v 空格分隔+top= 末段截尾+秒尾缀 s 剥离+mode 字母值。
func TestParseCheckAllRunNote(t *testing.T) {
	r := parseCheckAllRunNote("mode=merge-scoped rc=0 wall=2140s slotwait=45s hold=1980s test=1955s top=go test merge-scoped:1900s|go vet:120s|go build:60s")
	if r.mode != "merge-scoped" || r.rc != 0 || r.wall != 2140 || r.slotwait != 45 ||
		r.hold != 1980 || r.test != 1955 {
		t.Fatalf("解析面错: %+v", r)
	}
	// top= 段含空格不误吞——截尾后不残留进数件。
	if r.wall != 2140 {
		t.Fatalf("top= 截尾失效: %+v", r)
	}
	// top= 缺席形+败跑 rc=1。
	r2 := parseCheckAllRunNote("mode=full rc=1 wall=300s slotwait=0s hold=0s test=0s")
	if r2.mode != "full" || r2.rc != 1 || r2.hold != 0 {
		t.Fatalf("败跑档解析错: %+v", r2)
	}
}

// ②聚合——利用率=Σhold/(N槽×86400)（迁移种子 verify.test_slots=2：
//
//	hold=1728×2=3456 → 3456*100/(2*86400)=2%）、队峰/队末、跑数。
func TestVerifyShopSeg(t *testing.T) {
	pool := testutil.PoolIsolated(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal("fin migrate:", err)
	}
	checkAllRunSeed(t, ctx, pool,
		"mode=merge-scoped rc=0 wall=2140s slotwait=45s hold=1728s test=1900s top=x:1s", "1 hour")
	checkAllRunSeed(t, ctx, pool,
		"mode=full rc=1 wall=3000s slotwait=600s hold=2000s test=2800s top=y:1s", "2 hours")
	// 窗外行剔（25h 前——不入 24h 聚合）。
	checkAllRunSeed(t, ctx, pool,
		"mode=full rc=0 wall=9999s slotwait=9999s hold=9999s test=9999s top=z:1s", "25 hours")
	seg, bucket := (coreService{pool: pool}).verifyShopSeg(ctx)
	// hold=1728+2000=3728 → 3728*100/172800=2%；队峰=600 队末=600。
	for _, want := range []string{"24h:2跑", "利用:2%", "队峰:600s", "队末:600s"} {
		if !strings.Contains(seg, want) {
			t.Fatalf("段缺 %q: %q", want, seg)
		}
	}
	// 队末 600>300 → W 旗入桶；util 2% → u0。
	if bucket != "u0W" {
		t.Fatalf("指纹桶=%q want u0W", bucket)
	}
}

// ③零行档+车道数钳制——空窗「24h:0跑」u0；cfg 越界值回缺省2
//
//	（钳[1,5]同 checktest_slot 律）。
func TestVerifyShopSegEmptyAndSlotsClamp(t *testing.T) {
	pool := testutil.PoolIsolated(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal("fin migrate:", err)
	}
	seg, bucket := (coreService{pool: pool}).verifyShopSeg(ctx)
	if seg != "24h:0跑" || bucket != "u0" {
		t.Fatalf("零行档=%q/%q want 24h:0跑/u0", seg, bucket)
	}
	// cfg=9 越界→verifyTestSlots 回 2（分母不变=钳制在读径）。
	if _, err := pool.Exec(ctx,
		`UPDATE app_config SET value='9' WHERE key='verify.test_slots'`); err != nil {
		t.Fatal("cfg 桩:", err)
	}
	if got := (coreService{pool: pool}).verifyTestSlots(ctx); got != 2 {
		t.Fatalf("verifyTestSlots 越界=%d want 2", got)
	}
	// cfg=4 合法值生效——分母 4 槽：hold=3456 → 3456*100/(4*86400)=1%。
	if _, err := pool.Exec(ctx,
		`UPDATE app_config SET value='4' WHERE key='verify.test_slots'`); err != nil {
		t.Fatal("cfg 桩:", err)
	}
	checkAllRunSeed(t, ctx, pool,
		"mode=merge-scoped rc=0 wall=4000s slotwait=0s hold=3456s test=3800s top=x:1s", "1 hour")
	seg, _ = (coreService{pool: pool}).verifyShopSeg(ctx)
	if !strings.Contains(seg, "利用:1%") {
		t.Fatalf("4槽分母利用率错: %q", seg)
	}
}
