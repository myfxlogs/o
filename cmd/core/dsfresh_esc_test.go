// dsfresh_esc_test.go —— 数据集鲜度普查回放闸（O-60910 验收锚）：
// ①鲜数据+活心跳=零升件；②陈数据+活心跳=断流升件因=下游堵；
// ③陈数据+死心跳=断流因=单元死+采集死/unit_* 第二类同火；
// ④复绿=恢复行引升件#id 自闭；⑤量表心跳帧落账。
package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// dsSetup 独立 schema 全迁移+清场；注册表换桩件三 fixture（t1/t2/t3
// 同锚 md_ticks.recv_ts——name 即 scope 键，query 全串自供）。
func dsSetup(t *testing.T) (context.Context, coreService, func()) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event`, `DELETE FROM fin_employee_registry`,
		`DELETE FROM md_ticks`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	old := dsFeeds
	dsFeeds = []dsEntry{
		{name: "t1", query: `SELECT max(recv_ts) FROM md_ticks`, ttl: time.Hour,
			units: []string{"测试席甲"}, crit: "要害", watch: true},
		{name: "t2", query: `SELECT max(recv_ts) FROM md_ticks`, ttl: time.Hour,
			units: []string{"测试席乙", "未登记席"}, crit: "常态", watch: true},
		{name: "t3", query: `SELECT max(recv_ts) FROM md_funding`, ttl: time.Hour,
			units: nil, crit: "常态", watch: true},
		{name: "off1", watch: false, note: "登记不探面"},
	}
	return ctx, coreService{pool: pool}, func() { dsFeeds = old }
}

func dsTick(t *testing.T, ctx context.Context, svc coreService, age time.Duration) {
	t.Helper()
	// md_ticks SG 镜像面=(venue,inst_id) 唯一最新赢表——upsert 语义
	if _, err := svc.pool.Exec(ctx, `INSERT INTO md_ticks
		(ts,venue,inst_id,last,recv_ts) VALUES(now(),$1,$2,1,$3)
		ON CONFLICT (venue,inst_id) DO UPDATE SET recv_ts=EXCLUDED.recv_ts`,
		"okx", "BTC-USDT-SWAP", time.Now().Add(-age)); err != nil {
		t.Fatal(err)
	}
}

func dsBeat(t *testing.T, ctx context.Context, svc coreService, seat string, age time.Duration) {
	t.Helper()
	if _, err := svc.pool.Exec(ctx, `INSERT INTO fin_employee_registry
		(name,dept,title,status,last_beat) VALUES($1,'d','t','active',$2)`,
		seat, time.Now().Add(-age)); err != nil {
		t.Fatal(err)
	}
}

func dsEscN(t *testing.T, ctx context.Context, svc coreService, class, scope string) int {
	t.Helper()
	var n int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class=$1 AND esc_scope=$2`, class, scope).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func dsNote(t *testing.T, ctx context.Context, svc coreService, class, scope string) string {
	t.Helper()
	var n string
	if err := svc.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class=$1 AND esc_scope=$2
		ORDER BY id DESC LIMIT 1`, class, scope).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDsFreshDiscipline(t *testing.T) {
	ctx, svc, restore := dsSetup(t)
	defer restore()
	dead := map[string]time.Time{}

	// ①鲜数据+活心跳=零升件（t1/t2 由同表供——先落鲜行）
	dsTick(t, ctx, svc, time.Minute)
	dsBeat(t, ctx, svc, "测试席甲", time.Minute)
	dsBeat(t, ctx, svc, "测试席乙", time.Minute)
	svc.dsFreshnessCheck(ctx, dead)
	if n := dsEscN(t, ctx, svc, "断流", "ds_t1"); n != 0 {
		t.Fatalf("鲜数据误火 断流/ds_t1 n=%d", n)
	}

	// ②陈数据+活心跳=断流因=下游堵；无采集死
	if _, err := svc.pool.Exec(ctx, `DELETE FROM md_ticks`); err != nil {
		t.Fatal(err)
	}
	dsTick(t, ctx, svc, 3*time.Hour)
	svc.dsFreshnessCheck(ctx, dead)
	note := dsNote(t, ctx, svc, "断流", "ds_t1")
	if !strings.Contains(note, "下游堵") {
		t.Fatalf("因判错 note=%s", note)
	}
	if n := dsEscN(t, ctx, svc, dsUnitDeadClass, "unit_测试席甲"); n != 0 {
		t.Fatalf("活心跳误升单元死 n=%d", n)
	}
	// t2 席位缺=心跳不可考因（hbm——不假死不升单元死）
	if !strings.Contains(dsNote(t, ctx, svc, "断流", "ds_t2"), "心跳不可考") {
		t.Fatalf("hbm 因缺席 note=%s", dsNote(t, ctx, svc, "断流", "ds_t2"))
	}
	if n := dsEscN(t, ctx, svc, dsUnitDeadClass, "unit_未登记席"); n != 0 {
		t.Fatalf("席位缺误升单元死 n=%d", n)
	}

	// ③陈数据+死心跳=单元死/unit_* 第二类同火；断流开票不重复（未销
	// dedup——因翻面由单元死类承载，断流票点名时因=发球瞬判词）
	if _, err := svc.pool.Exec(ctx,
		`UPDATE fin_employee_registry SET last_beat=now()-interval '1 hour'
		 WHERE name='测试席甲'`); err != nil {
		t.Fatal(err)
	}
	svc.dsFreshnessCheck(ctx, dead)
	if n := dsEscN(t, ctx, svc, dsUnitDeadClass, "unit_测试席甲"); n != 1 {
		t.Fatalf("单元死未升 n=%d", n)
	}
	if n := dsEscN(t, ctx, svc, "断流", "ds_t1"); n != 1 {
		t.Fatalf("断流开票 churn n=%d（未销 dedup 应挡）", n)
	}

	// ④复绿=恢复行自闭（心跳回+数据回）
	if _, err := svc.pool.Exec(ctx,
		`UPDATE fin_employee_registry SET last_beat=now() WHERE name='测试席甲'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `DELETE FROM md_ticks`); err != nil {
		t.Fatal(err)
	}
	dsTick(t, ctx, svc, time.Minute)
	svc.dsFreshnessCheck(ctx, dead)
	var rec int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='恢复' AND note LIKE '%升件#%'`).Scan(&rec); err != nil {
		t.Fatal(err)
	}
	if rec == 0 {
		t.Fatal("复绿恢复行缺席——自闭径断")
	}

	// ⑤量表心跳帧落账（fp 前缀 v=——断流集变=新现实可多帧，≥1 即活）
	var gauge int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='ds_freshness' AND note LIKE 'v=%'`).Scan(&gauge); err != nil {
		t.Fatal(err)
	}
	if gauge < 1 {
		t.Fatalf("量表心跳帧缺席 n=%d", gauge)
	}
}

// TestDsFreshZeroRows 零行史=断供极端形——watch 面零行必升（t3
// md_funding 本 schema 无行）。
func TestDsFreshZeroRows(t *testing.T) {
	ctx, svc, restore := dsSetup(t)
	defer restore()
	dsTick(t, ctx, svc, time.Minute) // t1/t2 鲜
	svc.dsFreshnessCheck(ctx, map[string]time.Time{})
	if n := dsEscN(t, ctx, svc, "断流", "ds_t3"); n != 1 {
		t.Fatalf("零行史未升 断流/ds_t3 n=%d", n)
	}
	if !strings.Contains(dsNote(t, ctx, svc, "断流", "ds_t3"), "零行史") {
		t.Fatalf("零行史 note 缺词 %s", dsNote(t, ctx, svc, "断流", "ds_t3"))
	}
}
