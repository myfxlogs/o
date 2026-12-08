package hunger

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-68300 锚桩（WIP帽背压探针——在飞支>3→intake_freeze/回落→intake_resume
// 迁移沿写+三辅数 fp 迁移沿写）：
// ①4支在飞→freeze行落（实测数载 note）；②稳态重拍零重写；
// ③回落2支→resume行落；④landq 从无落成史→aux_landq fp=open，
// 落成行入→fp=clear；⑤收口>24h无复审→aux_review open，补复审过→clear；
// ⑥戳龄>36h支→aux_stamp open。

func intakecapFixture(t *testing.T) (*Sensor, *pgxpool.Pool) {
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

func intakeBranches(n int) []InflightBranch {
	var bs []InflightBranch
	for i := 0; i < n; i++ {
		bs = append(bs, InflightBranch{
			Name: fmt.Sprintf("feat/t%d", i),
			Tip:  fmt.Sprintf("%040x", i+1)})
	}
	return bs
}

func intakeSignalRows(t *testing.T, pool *pgxpool.Pool, scope string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT note FROM ops_event WHERE event='观测' AND esc_scope=$1 ORDER BY id`, scope)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func seedCloseout(t *testing.T, pool *pgxpool.Pool, sha string, ageH float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工席','施工收口','O-99999',
		   '[施工收口:O-99999] @ sha='||$1||'——intakecap锚测',
		   now()-make_interval(hours=>$2))`, sha, ageH); err != nil {
		t.Fatal(err)
	}
}

func seedReview(t *testing.T, pool *pgxpool.Pool, sha string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('复审席','复审过','', '复审过 sha='||$1||' 支=feat/t0 三维——锚测')`, sha); err != nil {
		t.Fatal(err)
	}
}

func TestIntakeCapHostGate(t *testing.T) {
	// O-79897 回归：o-core 容器面无 git/仓面=fail-closed 静默让位，
	// 不进入 probe 枚举，不写 intakecap_probe 败账/观测行。
	s, pool := intakecapFixture(t)
	ctx := context.Background()
	oldHost, oldInf := intakeHostFn, intakeInflightFn
	intakeHostFn = func(context.Context) bool { return false }
	intakeInflightFn = func(context.Context) ([]InflightBranch, error) {
		return nil, fmt.Errorf("git for-each-ref 败: host gate 未拦")
	}
	defer func() { intakeHostFn, intakeInflightFn = oldHost, oldInf }()

	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("宿主缺席应静默让位非上抛: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_scope IN ($1,$2,$3,$4)`,
		intakeFreezeScope, intakeResumeScope, intakeAuxLandq, intakeAuxStamp).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("宿主缺席不应落 probe 行: %d", n)
	}
}

func TestIntakeCapFreezeResume(t *testing.T) {
	s, pool := intakecapFixture(t)
	ctx := context.Background()
	branches := intakeBranches(4)
	oldHost, oldInf, oldStamp := intakeHostFn, intakeInflightFn, intakeStampAgeFn
	intakeHostFn = func(context.Context) bool { return true }
	intakeInflightFn = func(context.Context) ([]InflightBranch, error) { return branches, nil }
	intakeStampAgeFn = func(string) (time.Duration, bool) { return 0, false }
	defer func() { intakeHostFn, intakeInflightFn, intakeStampAgeFn = oldHost, oldInf, oldStamp }()

	// ①4支在飞>3→freeze行
	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("拍1败: %v", err)
	}
	fr := intakeSignalRows(t, pool, intakeFreezeScope)
	if len(fr) != 1 || !strings.Contains(fr[0], "在飞支=4") {
		t.Fatalf("freeze行缺/数不符: %v", fr)
	}

	// ②稳态重拍→零重写（迁移沿语义）
	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("拍2败: %v", err)
	}
	if got := len(intakeSignalRows(t, pool, intakeFreezeScope)); got != 1 {
		t.Fatalf("稳态重拍重写 freeze 行数=%d", got)
	}

	// ③回落2支→resume行
	intakeInflightFn = func(context.Context) ([]InflightBranch, error) { return intakeBranches(2), nil }
	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("拍3败: %v", err)
	}
	rs := intakeSignalRows(t, pool, intakeResumeScope)
	if len(rs) != 1 || !strings.Contains(rs[0], "在飞支=2") {
		t.Fatalf("resume行缺/数不符: %v", rs)
	}
	// 再回落拍→resume 不重写
	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("拍4败: %v", err)
	}
	if got := len(intakeSignalRows(t, pool, intakeResumeScope)); got != 1 {
		t.Fatalf("resume 稳态重写行数=%d", got)
	}
}

func TestIntakeCapAuxSignals(t *testing.T) {
	s, pool := intakecapFixture(t)
	ctx := context.Background()
	oldHost, oldInf, oldStamp := intakeHostFn, intakeInflightFn, intakeStampAgeFn
	intakeHostFn = func(context.Context) bool { return true }
	intakeInflightFn = func(context.Context) ([]InflightBranch, error) { return intakeBranches(1), nil }
	// 戳龄注入：tip 全 40hex——%040x 产 '000...001' 非纯 hex 前缀序——
	// stampAge 按 tip 命中与否分戳龄（锚测两支：一超龄一鲜）。
	intakeStampAgeFn = func(tip string) (time.Duration, bool) {
		if strings.HasSuffix(tip, "1") {
			return 40 * time.Hour, true // >36h 阈
		}
		return 2 * time.Hour, false // 无戳不入集
	}
	defer func() { intakeHostFn, intakeInflightFn, intakeStampAgeFn = oldHost, oldInf, oldStamp }()

	// 拍1：无落地行=landq 陈；无收口=review 无缺口（gap=0 非 open——
	// 辅数语义=缺口存在与否非收口总数）；戳龄 1 支超龄→stamp open。
	seedCloseout(t, pool, strings.Repeat("a", 40), 30) // >24h 无复审过→gap=1
	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("拍1败: %v", err)
	}
	for scope, want := range map[string]bool{
		intakeAuxLandq:  true, // 从无落成史=陈
		intakeAuxStamp:  true, // 1支戳龄40h>36h
		intakeAuxReview: true, // 收口30h无复审
	} {
		rows := intakeSignalRows(t, pool, scope)
		if len(rows) != 1 || !strings.Contains(rows[0], "fp=open") {
			t.Fatalf("%s 首拍应 fp=open 行: %v", scope, rows)
		}
		_ = want
	}
	// 稳态重拍→辅数零重写
	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("拍2败: %v", err)
	}
	for _, scope := range []string{intakeAuxLandq, intakeAuxStamp, intakeAuxReview} {
		if got := len(intakeSignalRows(t, pool, scope)); got != 1 {
			t.Fatalf("%s 稳态重写行数=%d", scope, got)
		}
	}

	// 落成行+复审过补齐→三辅数 fp=clear 迁移沿写
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','','落成 支=feat/t0 尖=x merge=y')`); err != nil {
		t.Fatal(err)
	}
	seedReview(t, pool, strings.Repeat("a", 40))
	if err := s.ProbeIntakeCap(ctx); err != nil {
		t.Fatalf("拍3败: %v", err)
	}
	for scope, clearNote := range map[string]string{
		intakeAuxLandq:  "landq滞留=",
		intakeAuxReview: "复审缺口=0",
	} {
		rows := intakeSignalRows(t, pool, scope)
		if len(rows) != 2 || !strings.Contains(rows[1], "fp=clear") ||
			!strings.Contains(rows[1], clearNote) {
			t.Fatalf("%s 复位行缺: %v", scope, rows)
		}
	}
	// stamp 仍 open（戳龄未变）→不重写
	if got := len(intakeSignalRows(t, pool, intakeAuxStamp)); got != 1 {
		t.Fatalf("stamp 误写行数=%d", got)
	}
}
