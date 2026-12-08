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
		WHERE event IN ('升件','候票','观测') AND esc_class='神经坏死' AND esc_scope LIKE 'nerve_dead_crit/%'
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
		WHERE event IN ('升件','候票','观测') AND esc_class='神经坏死'`).Scan(&n)
	if n != 1 {
		t.Fatalf("二拍 crit 升件=%d want=1（去重窗内不重落）", n)
	}
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='观测' AND esc_scope='nerve_dead/ut_nosrc'`).Scan(&n)
	if n != 1 {
		t.Fatalf("二拍 noncrit 观测=%d want=1（节流不重落）", n)
	}
}

// TestNerveFuncVital O-69400 件③锚：func_ticket 功能证据链机读化——
// 机械判活（ops_seat 近搏）叠加 digest 判词：starved/断供/陈旧/契约破
// 全判 fdead 死因F→crit 升件；action 新证复活。四源断链全谱实证。
func TestNerveFuncVital(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	s := New(pool, nil)
	reg := `{"nerves":[
	 {"id":"ut_func","kind":"organ","period_s":300,"crit":true,"beat_src":"ops_seat:UTSEAT","func_ticket":"ut_digest","invariant":"t"},
	 {"id":"ut_func_absent","kind":"organ","period_s":300,"crit":true,"beat_src":"ops_seat:UTSEAT","func_ticket":"ut_digest_absent","invariant":"t"}]}`
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value,updated_by) VALUES('ops.nerve_registry',$1,'test')
		 ON CONFLICT (key) DO UPDATE SET value=$1`, reg); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM app_config WHERE key='ops.nerve_registry' AND updated_by='test'`)
	// 机械活证：UTSEAT 席位近搏（两神经同 beat_src——机械面全活，
	// 功能面由 digest 判词单变量驱动）。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,note,ts) VALUES('UTSEAT','记事','t',now())`); err != nil {
		t.Fatal(err)
	}
	checkVital := func(id, wantVital, wantCause string) {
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
	// ①digest 末行缺席（ut_digest_absent 从未产出）+starved 判词
	// （ut_digest 末行=starved）→两神经皆 fdead/F。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('配管','量表','ut_digest','{"v":1,"verdict":"starved","skips":{"idle_missing":120}}',now())`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	checkVital("ut_func", "fdead", "F")
	checkVital("ut_func_absent", "fdead", "F")
	// ②陈旧 digest（>3h 判词面断供）仍 fdead——新行 id 更大但 ts 旧。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('配管','量表','ut_digest','{"v":1,"verdict":"action"}',now()-interval '4 hours')`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	checkVital("ut_func", "fdead", "F")
	// ③契约破（note 非 JSON）=证据不可读按断链 fdead。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('配管','量表','ut_digest','plain-text-not-json',now())`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	checkVital("ut_func", "fdead", "F")
	// ④新证 action（末行鲜+判词活）→复活 alive（功能死非终态——
	// 证据链恢复即复活，升件去重窗内不重落由 escpost 管）。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('配管','量表','ut_digest','{"v":1,"verdict":"action","moves":3}',now())`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	checkVital("ut_func", "alive", "")
	// ⑤crit fdead→脉象升件在案（scope 前缀 nerve_dead_crit 反射弧接口位；
	// 末拍 census 中 ut_func_absent 仍 fdead=断链神经在列——升件聚合行
	// note 必载其名）。
	if err := s.ProbeNervePulse(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='神经坏死' AND esc_scope LIKE 'nerve_dead_crit/%'
		  AND note LIKE '%ut_func_absent%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("fdead crit 升件行=%d want=1", n)
	}
	defer func() {
		pool.Exec(ctx, `DELETE FROM ops_event WHERE seat IN ('UTSEAT','配管')`)
		pool.Exec(ctx, `DELETE FROM fin_nerve_census WHERE nerve_id LIKE 'ut_%' OR nerve_id LIKE 'unreg:%'`)
		pool.Exec(ctx, `DELETE FROM ops_event WHERE esc_scope LIKE 'nerve_dead%'`)
	}()
}

// TestNerveFreezeHeadlessClamp O-70210 根修锚：①freeze_gate 两态——
// gate=false→vital=frozen 落注记不判死；gate=true→死判恢复；
// ②headless:T beat 方言——ops_headless.last_activity=末搏；
// ③未来搏 silence 负值钳零；④silStr nil→「无搏」非「静默-1s」。
func TestNerveFreezeHeadlessClamp(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	s := New(pool, nil)
	reg := `{"nerves":[
	 {"id":"ut_frozen","kind":"unit","period_s":300,"crit":true,"beat_src":"ops_seat:UTFZ","freeze_gate":"ut.freeze_gate","invariant":"t"},
	 {"id":"ut_headless","kind":"unit","period_s":300,"crit":true,"beat_src":"headless:UTDS","invariant":"t"}]}`
	for _, q := range []string{
		`INSERT INTO app_config(key,value,updated_by) VALUES('ops.nerve_registry',$1,'test')
		 ON CONFLICT (key) DO UPDATE SET value=$1`,
		`INSERT INTO app_config(key,value,updated_by) VALUES('ut.freeze_gate','false'::jsonb,'test')
		 ON CONFLICT (key) DO UPDATE SET value='false'::jsonb`,
		// UTDS 末搏=未来 2s——负值龄钳零断言面（hasBeat=true 路径）
		`INSERT INTO ops_headless(ticket,seat,state,last_activity)
		 VALUES('UTDS','测','alive',now()+interval '2 seconds')
		 ON CONFLICT (ticket) DO UPDATE SET last_activity=now()+interval '2 seconds'`,
	} {
		var err error
		if q == `INSERT INTO app_config(key,value,updated_by) VALUES('ops.nerve_registry',$1,'test')
		 ON CONFLICT (key) DO UPDATE SET value=$1` {
			_, err = pool.Exec(ctx, q, reg)
		} else {
			_, err = pool.Exec(ctx, q)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		pool.Exec(ctx, `DELETE FROM app_config WHERE key IN ('ops.nerve_registry','ut.freeze_gate') AND updated_by='test'`)
		pool.Exec(ctx, `DELETE FROM ops_headless WHERE ticket='UTDS'`)
		pool.Exec(ctx, `DELETE FROM fin_nerve_census WHERE nerve_id LIKE 'ut_%'`)
		pool.Exec(ctx, `DELETE FROM ops_event WHERE esc_scope LIKE 'nerve_dead%'`)
	}()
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
	// 冻结态一拍：ut_frozen 被闸压成 frozen（原本 nobeat=B——零行死判被合法化）；
	// ut_headless 活（未来搏→alive+silence 钳零）。
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	check("ut_frozen", "frozen", "G")
	check("ut_headless", "alive", "")
	var sil float64
	if err := pool.QueryRow(ctx, `SELECT silence_s FROM fin_nerve_census
		WHERE nerve_id='ut_headless' ORDER BY id DESC LIMIT 1`).Scan(&sil); err != nil {
		t.Fatal(err)
	}
	if sil != 0 {
		t.Fatalf("未来搏 silence_s=%v want=0（负值龄钳零）", sil)
	}
	// pulse：frozen/alive 双双不响——零升件零观测。
	if err := s.ProbeNervePulse(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_scope LIKE 'nerve_dead%' AND note LIKE '%ut_%'`).Scan(&n)
	if n != 0 {
		t.Fatalf("冻结/活件不应响=%d", n)
	}
	// 解冻一拍：gate=true→死判恢复——ut_frozen 回 nobeat=B→crit 升件真报警。
	if _, err := pool.Exec(ctx,
		`UPDATE app_config SET value='true'::jsonb WHERE key='ut.freeze_gate'`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeNerveCensus(ctx); err != nil {
		t.Fatal(err)
	}
	check("ut_frozen", "nobeat", "B")
	if err := s.ProbeNervePulse(ctx); err != nil {
		t.Fatal(err)
	}
	pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='神经坏死' AND note LIKE '%ut_frozen%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("解冻后真死 crit 升件=%d want=1", n)
	}
	// silStr 显示面：nil→无搏（旧 orF=-1 印「静默-1s」病案根修）；负值钳零。
	if got := silStr(nil); got != "无搏" {
		t.Fatalf("silStr(nil)=%q want=无搏", got)
	}
	neg := -1.0
	if got := silStr(&neg); got != "静默0s" {
		t.Fatalf("silStr(-1)=%q want=静默0s", got)
	}
}
