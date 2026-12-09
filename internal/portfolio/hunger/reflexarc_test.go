package hunger

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-69090 锚：反射弧枚举表驱动停件——触发→config_bool 幂等写+「急诊反射」
// 烙痕行（前值+复活径随行）；已停=静默不重复烙痕；trigger_sql 含分号=
// 词表外拒 fail-closed；触发读败=上抛归拍级自报非静默。

func reflexFixture(t *testing.T) (*Sensor, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return New(pool, cfg), pool
}

// seedArc 测试弧行（bleed 唯一——判据/停件全注入不碰 fin_0330 种子行）。
func seedArc(t *testing.T, pool *pgxpool.Pool, bleed, trigSQL, key, val string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO fin_reflex_arc(bleed,trigger_desc,trigger_sql,stop_kind,stop_key,stop_value,revive_path,note)
		 VALUES($1,'测试判据',$2,'config_bool',$3,$4,'测试复活径——复审席判复显式翻回','测试')`,
		bleed, trigSQL, key, val); err != nil {
		t.Fatal(err)
	}
}

// reflexRows 烙痕行数（note 载反射=<bleed> 定位——种子弧行不干扰计数）。
func reflexRows(t *testing.T, pool *pgxpool.Pool, bleed string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ops_event WHERE event='急诊反射' AND note LIKE '%反射='||$1||' %'`,
		bleed).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestProbeReflexArcQuietOnNoTrigger 触发假=零写零烙痕（静默是常态）。
func TestProbeReflexArcQuietOnNoTrigger(t *testing.T) {
	s, pool := reflexFixture(t)
	ctx := context.Background()
	seedArc(t, pool, "测试弧静", "false", "zz.reflex.quiet", "true")
	if err := s.ProbeReflexArc(ctx); err != nil {
		t.Fatalf("probe: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM app_config WHERE key='zz.reflex.quiet'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 || reflexRows(t, pool, "测试弧静") != 0 {
		t.Fatalf("未触发误写: cfg=%d 烙痕=%d", n, reflexRows(t, pool, "测试弧静"))
	}
}

// TestProbeReflexArcFiresAndBrands 触发真→停件落+烙痕行载前值/复活径。
func TestProbeReflexArcFiresAndBrands(t *testing.T) {
	s, pool := reflexFixture(t)
	ctx := context.Background()
	seedArc(t, pool, "测试弧响", "true", "zz.reflex.fire", "true")
	if err := s.ProbeReflexArc(ctx); err != nil {
		t.Fatalf("probe: %v", err)
	}
	var val, actor string
	if err := pool.QueryRow(ctx,
		`SELECT value#>>'{}', updated_by FROM app_config WHERE key='zz.reflex.fire'`).Scan(&val, &actor); err != nil {
		t.Fatalf("停件未落: %v", err)
	}
	if val != "true" || actor != "reflex-arc" {
		t.Fatalf("停件值/审计列错: val=%s actor=%s", val, actor)
	}
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='急诊反射' AND note LIKE '%反射=测试弧响 %'
		 ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("烙痕行缺: %v", err)
	}
	for _, want := range []string{"前值=<ABSENT>", "复活=", "停=config_bool:zz.reflex.fire"} {
		if !strings.Contains(note, want) {
			t.Fatalf("烙痕 note 缺 %q: %s", want, note)
		}
	}
}

// TestProbeReflexArcIdempotent 已停=静默——再拍不重复写不重复烙痕
// （反射单向：只写 stop_value 永不翻回，复活必经第二层会话判复）。
func TestProbeReflexArcIdempotent(t *testing.T) {
	s, pool := reflexFixture(t)
	ctx := context.Background()
	seedArc(t, pool, "测试弧等", "true", "zz.reflex.idem", "true")
	for i := 0; i < 2; i++ {
		if err := s.ProbeReflexArc(ctx); err != nil {
			t.Fatalf("probe %d: %v", i, err)
		}
	}
	if n := reflexRows(t, pool, "测试弧等"); n != 1 {
		t.Fatalf("幂等失效：烙痕行=%d（应=1）", n)
	}
}

// TestProbeReflexArcRejectsSemicolon trigger_sql 含分号=词表外拒——
// 册行虽迁移审查面，码面双闸防注入面（fail-closed 不发不写）。
func TestProbeReflexArcRejectsSemicolon(t *testing.T) {
	s, pool := reflexFixture(t)
	ctx := context.Background()
	seedArc(t, pool, "测试弧注", "true; SELECT 1", "zz.reflex.inj", "true")
	err := s.ProbeReflexArc(ctx)
	if err == nil || !strings.Contains(err.Error(), "分号") {
		t.Fatalf("分号闸未响: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM app_config WHERE key='zz.reflex.inj'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("词表外判据仍写停件——fail-closed 失效")
	}
}

// O-70710 锚：错单撒弧册行 trigger_sql=真单径判据——fin_strategy.
// template_ref LIKE 'simdrill%' 演习腿 failed/ambiguous 不计入
// （30min 重试波≥5 误触 kill_switch 实证#84893）；真单腿与判不出
// 腿（strategy 缺席/模板 NULL）全计=spec 铁界宁可误报不漏报。
// 测试直取册行 SQL 求值——判据本体在册不在码，断言对象=迁移后真行。
func TestReflexArcDrillLegsExcluded(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	var trig string
	if err := pool.QueryRow(ctx,
		`SELECT trigger_sql FROM fin_reflex_arc WHERE bleed='错单撒'`).Scan(&trig); err != nil {
		t.Fatalf("错单撒弧册行缺: %v", err)
	}
	if !strings.Contains(trig, "simdrill") {
		t.Fatalf("册行判据缺演习腿过滤（O-70710 迁移未生效）: %s", trig)
	}
	eval := func() bool {
		var fired bool
		if err := pool.QueryRow(ctx,
			`SELECT COALESCE((`+trig+`)::boolean,false)`).Scan(&fired); err != nil {
			t.Fatalf("册行判据求值败: %v", err)
		}
		return fired
	}
	mkLeg := func(strategyID *int64) {
		var xid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state,strategy_ref)
			VALUES('OKB-USDT-SWAP',25,'failed',$1) RETURNING id`, strategyID).Scan(&xid); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit)
			VALUES($1,1,$2,'okx','buy','OKB-USDT',25,'failed','quote')`,
			xid, fmt.Sprintf("cl-drill-%d", xid)); err != nil {
			t.Fatal(err)
		}
	}
	var drillSid, realSid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		VALUES('drill-i','simdrill','live',1,'okx') RETURNING id`).Scan(&drillSid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		VALUES('real-i','trend-x','live',1,'okx') RETURNING id`).Scan(&realSid); err != nil {
		t.Fatal(err)
	}
	// 6 条演习腿 failed（≥5 阈上——旧口径必误触）→ 新判据=0 计不触发
	for i := 0; i < 6; i++ {
		mkLeg(&drillSid)
	}
	if eval() {
		t.Fatal("演习腿 failed/ambiguous 计入判据——O-70710 过滤失效")
	}
	// 4 真单腿+1 判不出腿（strategy 缺席）=5 计→触发（真失败不弱化）
	for i := 0; i < 4; i++ {
		mkLeg(&realSid)
	}
	mkLeg(nil)
	if !eval() {
		t.Fatal("真单/判不出腿 failed 未计入——判据弱化（spec 铁界违例）")
	}
}

// TestProbeReflexArcTriggerReadFail 触发判据读败=上抛归拍级自报——
// 不知失血否=不裸停（fail-closed 不发也不静默吞）。
func TestProbeReflexArcTriggerReadFail(t *testing.T) {
	s, pool := reflexFixture(t)
	ctx := context.Background()
	seedArc(t, pool, "测试弧盲", "(SELECT count(*) FROM no_such_table_xyz)", "zz.reflex.blind", "true")
	if err := s.ProbeReflexArc(ctx); err == nil {
		t.Fatal("判据读败被静默吞——探针自身病须上抛")
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM app_config WHERE key='zz.reflex.blind'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("判据读败仍发停件——fail-closed 失效")
	}
}

// O-71090 锚：密钥泄弧判据精度——#98291（MT5 DNS/connect 缺凭据）/
// #98324（OKX 私流断流排查提示）运维词重放不命中 venue 拒绝指纹；
// 真实泄露指纹（binance -2015/OKX sCode 50119 族）翻真。判据本体=
// fin_0383 册行真 SQL（判据在册不在码——断言对象=迁移后真行）。
func TestReflexArcCredentialPreciseReplay(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	var trig string
	if err := pool.QueryRow(ctx,
		`SELECT trigger_sql FROM fin_reflex_arc WHERE bleed='密钥泄'`).Scan(&trig); err != nil {
		t.Fatalf("密钥泄弧册行缺: %v", err)
	}
	// 抽判据正则（册行 ~* '<re>'——迁移件内无嵌套单引号）
	i := strings.Index(trig, "~* '")
	if i < 0 {
		t.Fatalf("册行判据无 ~* 正则面: %s", trig)
	}
	rest := trig[i+len("~* '"):]
	j := strings.Index(rest, "'")
	if j < 0 {
		t.Fatalf("册行判据正则截断败: %s", trig)
	}
	re := rest[:j]

	// ①重放原文逐条不命中（精度断言——与窗内存量行零耦合）
	for _, n := range []string{
		"账户实读缺凭据/会话：xmglobal:110660304——mt5 会话读败: 阶段=connect: ConnectEx: rpc error: code = Unavailable desc = connection error",
		"v=2612090704 面断流 OKX 私有 WS：末鲜 12-09 06:50Z（陈 14m14s）——超 dead 阈 2m0s。查 SG o-core 私流守日志（凭据/OKX WS 断连）",
		"凭据词族升级：note 载密钥运维提示——查档非泄面",
	} {
		var hit bool
		if err := pool.QueryRow(ctx, `SELECT ($1::text ~* $2)`, n, re).Scan(&hit); err != nil {
			t.Fatal(err)
		}
		if hit {
			t.Fatalf("运维词重放命中泄露指纹（O-71090 误判复发）: %s", n)
		}
	}

	// ②窗内命中计数差分：插两条重放升件行→计数零增量（不翻闸实证——
	//    差分式断言免疫共享库窗内存量行/跨跑残留污染）
	countHit := func() int {
		var n int
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM ops_event WHERE event='升件'
			 AND ts>now()-interval '30 minutes' AND note ~* $1`, re).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	n0 := countHit()
	for _, n := range []string{
		"账户实读缺凭据/会话：xmglobal:110660304——mt5 会话读败: 阶段=connect: ConnectEx: rpc error: code = Unavailable desc = connection error",
		"v=2612090704 面断流 OKX 私有 WS：末鲜 12-09 06:50Z（陈 14m14s）——超 dead 阈 2m0s。查 SG o-core 私流守日志（凭据/OKX WS 断连）",
	} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note) VALUES('o-core','升件','',$1)`, n); err != nil {
			t.Fatal(err)
		}
	}
	if n1 := countHit(); n1 != n0 {
		t.Fatalf("运维词升件被计入泄露指纹（窗内命中 %d→%d）——判据仍宽", n0, n1)
	}

	// ③真实泄露指纹→册行判据翻真（venue 侧拒绝实证族——binance -2015
	//    +OKX sCode 50119 双源各一，30min≥2 阈达成）
	for _, n := range []string{
		"dci CALL USDT/BTC: binance code=-2015 Invalid API-key/IP/permissions",
		"okx 下单败: okx code=1/50119 msg=Invalid OKX-ACCESS-KEY",
	} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note) VALUES('o-core','升件','',$1)`, n); err != nil {
			t.Fatal(err)
		}
	}
	var fired bool
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE((`+trig+`)::boolean,false)`).Scan(&fired); err != nil {
		t.Fatalf("册行判据求值败: %v", err)
	}
	if !fired {
		t.Fatal("真实泄露指纹未触发——判据过紧（spec④验收面失效）")
	}
}
