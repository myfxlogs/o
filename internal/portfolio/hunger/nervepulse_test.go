// nervepulse_test.go —— O-69100 本体觉双细胞锚：①判读口径纯函数
// ②真库 census 落账+黑户diff+脉象crit升件/noncrit观测幂等。
package hunger

import (
	"context"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestNerveVital(t *testing.T) {
	now := time.Now()
	// 活证：静默<3×期望
	if v, c := nerveVital(300, now.Add(-400*time.Second), true, "ops_seat:x", now); v != "alive" || c != "" {
		t.Fatalf("alive 判读=%s/%s", v, c)
	}
	// 超阈：unit 源→B 心跳缺席
	if v, c := nerveVital(300, now.Add(-2000*time.Second), true, "ops_seat:x", now); v != "stale" || c != "B" {
		t.Fatalf("stale-B 判读=%s/%s", v, c)
	}
	// 超阈：table 源→A 数据陈腐
	if v, c := nerveVital(120, now.Add(-2000*time.Second), true, "table:t:c", now); v != "stale" || c != "A" {
		t.Fatalf("stale-A 判读=%s/%s", v, c)
	}
	// 无搏+src=none→E 能力缺失;有源无行→B
	if v, c := nerveVital(300, time.Time{}, false, "none", now); v != "nobeat" || c != "E" {
		t.Fatalf("nobeat-E 判读=%s/%s", v, c)
	}
	if v, c := nerveVital(300, time.Time{}, false, "ops_seat:x", now); v != "nobeat" || c != "B" {
		t.Fatalf("nobeat-B 判读=%s/%s", v, c)
	}
	// period_s=0 事件驱：24h 底线
	if v, _ := nerveVital(0, now.Add(-25*time.Hour), true, "roster:x", now); v != "stale" {
		t.Fatalf("事件驱 24h 底线判读=%s", v)
	}
	if v, _ := nerveVital(0, now.Add(-1*time.Hour), true, "roster:x", now); v != "alive" {
		t.Fatalf("事件驱近搏判读=%s", v)
	}
}

// TestNerveCensusPulse 真库锚：登记册两神经（一活一 crit 死）+黑户席位
// →census 落行+脉象 crit 升件落 ops_event。
func TestNerveCensusPulse(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	s := New(pool, nil)
	// 登记册覆写测试册（ON CONFLICT 幂等——测后还原由 cleanup 兜底:
	// 直接 DELETE 测毕行,生产册由迁移种子在）。
	reg := `{"nerves":[
	 {"id":"ut_alive","kind":"unit","period_s":300,"crit":false,"beat_src":"ops_seat:UTSEAT","invariant":"t"},
	 {"id":"ut_critdead","kind":"unit","period_s":300,"crit":true,"beat_src":"ops_seat:UTDEAD","invariant":"t"},
	 {"id":"ut_nosrc","kind":"unit","period_s":300,"crit":false,"beat_src":"none","invariant":"t"}]}`
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value,updated_by) VALUES('ops.nerve_registry',$1,'test')
		 ON CONFLICT (key) DO UPDATE SET value=$1`, reg); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM app_config WHERE key='ops.nerve_registry' AND updated_by='test'`)
	// 活神经末搏=now;死神经末搏=10天前;黑户席位近搏。
	for _, q := range []string{
		`INSERT INTO ops_event(seat,event,note,ts) VALUES('UTSEAT','记事','t',now())`,
		`INSERT INTO ops_event(seat,event,note,ts) VALUES('UTDEAD','记事','t',now()-interval '10 days')`,
		`INSERT INTO ops_event(seat,event,note,ts) VALUES('UTBLACK','记事','t',now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		for _, s2 := range []string{"UTSEAT", "UTDEAD", "UTBLACK"} {
			pool.Exec(ctx, `DELETE FROM ops_event WHERE seat=$1`, s2)
		}
		pool.Exec(ctx, `DELETE FROM fin_nerve_census WHERE nerve_id LIKE 'ut_%' OR nerve_id LIKE 'unreg:%'`)
		pool.Exec(ctx, `DELETE FROM ops_event WHERE esc_scope LIKE 'nerve_dead%'`)
	}()
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	// census 落行断言：ut_alive=alive / ut_critdead=stale+B / ut_nosrc=nobeat+E /
	// unreg:seat:UTBLACK=unreg+D。
	check := func(id, wantVital, wantCause string) {
		t.Helper()
		var vital, cause string
		if err := pool.QueryRow(ctx, `SELECT vital,cause_class FROM fin_nerve_census
			WHERE nerve_id=$1 ORDER BY id DESC LIMIT 1`, id).Scan(&vital, &cause); err != nil {
			t.Fatalf("%s 无 census 行: %v", id, err)
		}
		if vital != wantVital || cause != wantCause {
			t.Fatalf("%s vital=%s/%s want=%s/%s", id, vital, cause, wantVital, wantCause)
		}
	}
	check("ut_alive", "alive", "")
	check("ut_critdead", "stale", "B")
	check("ut_nosrc", "nobeat", "E")
	check("unreg:seat:UTBLACK", "unreg", "D")
	// 脉象：crit 死→升件行（class=神经坏死 scope 前缀 nerve_dead_crit）;
	// noncrit stale/nobeat→观测行;unreg 不响。
	if err := s.ProbeNervePulse(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='神经坏死' AND esc_scope LIKE 'nerve_dead_crit/%'
		  AND note LIKE '%ut_critdead%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("crit 升件行=%d want=1", n)
	}
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='观测' AND esc_scope='nerve_dead/ut_nosrc'`).Scan(&n)
	if n != 1 {
		t.Fatalf("noncrit 观测行=%d want=1", n)
	}
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_scope LIKE '%UTBLACK%'`).Scan(&n)
	if n != 0 {
		t.Fatalf("unreg 不应响=%d", n)
	}
	// 幂等：再拍一轮 census+pulse——crit 升件被 Insert 去重窗抑,
	// noncrit 观测被节流抑（同 vital 6h 窗）。
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeNervePulse(ctx); err != nil {
		t.Fatal(err)
	}
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='神经坏死'`).Scan(&n)
	if n != 1 {
		t.Fatalf("二拍 crit 升件=%d want=1（去重窗内不重落）", n)
	}
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='观测' AND esc_scope='nerve_dead/ut_nosrc'`).Scan(&n)
	if n != 1 {
		t.Fatalf("二拍 noncrit 观测=%d want=1（节流不重落）", n)
	}
}
