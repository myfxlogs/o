package hunger

import (
	"context"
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
