package main

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// —— O-100020 入流衰减量表段桩测（spec 验收=分族周衰减率入册+族键
// 与 O-100018 簇化同源+零新采集——ops_event/fin_econ_lesson 既有行
// 族键聚合，值入帧不入纹）。

func inflowMigrate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal("fin migrate:", err)
	}
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal("md migrate:", err)
	}
	// fin_0102 种案回填两行 semantic_caliber——族计数须确定性，清场。
	if _, err := pool.Exec(ctx, `DELETE FROM fin_econ_lesson`); err != nil {
		t.Fatal("lesson 清场:", err)
	}
}

// esc 面族桩——class@scope 族在 cur(7d 内)/prev(7-14d) 周各落 n 行。
func inflowEscSeed(t *testing.T, pool *pgxpool.Pool, class, scope, week string, n int) {
	t.Helper()
	age := "1 day"
	if week == "prev" {
		age = "10 days"
	}
	for i := 0; i < n; i++ {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope,ts)
			 VALUES('探测席','升件','o-100020','桩',$1,$2,now()-$3::interval)`,
			class, scope, age); err != nil {
			t.Fatalf("esc 桩 %s@%s/%s: %v", class, scope, week, err)
		}
	}
}

// lesson 面族桩——kind|reason 族同周窗分布（reason=死因族键，与
// deadSignature 分组口径同源）。
func inflowLessonSeed(t *testing.T, pool *pgxpool.Pool, kind, reason, week string, n int) {
	t.Helper()
	age := "1 day"
	if week == "prev" {
		age = "10 days"
	}
	for i := 0; i < n; i++ {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO fin_econ_lesson(kind,entity_ref,numbers,ts)
			 VALUES($1,$2,$3::jsonb,now()-$4::interval)`,
			kind, "o100020-"+reason+"-"+week+"-"+string(rune('a'+i)),
			`{"reason":"`+reason+`"}`, age); err != nil {
			t.Fatalf("lesson 桩 %s|%s/%s: %v", kind, reason, week, err)
		}
	}
}

// eng lesson 面族桩——signature=矿工聚类签名族键（fin_0120 本体）。
func inflowEngSeed(t *testing.T, pool *pgxpool.Pool, sig, week string, n int) {
	t.Helper()
	age := "1 day"
	if week == "prev" {
		age = "10 days"
	}
	for i := 0; i < n; i++ {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO fin_eng_lesson(signature,numbers,ts)
			 VALUES($1,'{}'::jsonb,now()-$2::interval)`,
			sig, age); err != nil {
			t.Fatalf("eng 桩 %s/%s: %v", sig, week, err)
		}
	}
}

// ①分族周衰减率——esc 族 prev4/cur2=+50% 衰减、prev0/cur3=新生、
// cur0/prev3=绝迹；lesson 族 prev2/cur4=−100% 未衰减如实负值；
// eng 族 signature 键 prev1/cur3=−200% 未衰减。
func TestInflowSegDecay(t *testing.T) {
	pool := testutil.PoolIsolated(t)
	inflowMigrate(t, pool)
	ctx := context.Background()
	inflowEscSeed(t, pool, "O100020A", "SA", "prev", 4)
	inflowEscSeed(t, pool, "O100020A", "SA", "cur", 2)
	inflowEscSeed(t, pool, "O100020B", "SB", "cur", 3)  // prev=0 新生
	inflowEscSeed(t, pool, "O100020C", "SC", "prev", 3) // cur=0 绝迹
	inflowLessonSeed(t, pool, "settled_loss", "margin_call", "prev", 2)
	inflowLessonSeed(t, pool, "settled_loss", "margin_call", "cur", 4)
	inflowEngSeed(t, pool, "O100020E@SE", "prev", 1)
	inflowEngSeed(t, pool, "O100020E@SE", "cur", 3)
	got := (coreService{pool: pool}).inflowSeg(ctx)
	for _, want := range []string{
		"O100020A@SA:2/4→+50%", // 衰减=学会正向
		"O100020B@SB:3/0→新生",
		"O100020C@SC:0/3→绝迹",
		"lesson:settled_loss|margin_call:4/2→-100%",
		"eng:O100020E@SE:3/1→-200%",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("缺族段 %q: %s", want, got)
		}
	}
}

// ②topN 截断+「…+N族」计数——7 族只列 5，余 2 并计数。
func TestInflowSegTopN(t *testing.T) {
	pool := testutil.PoolIsolated(t)
	inflowMigrate(t, pool)
	ctx := context.Background()
	for i := 0; i < 7; i++ {
		inflowEscSeed(t, pool, "O100020T", "S"+string(rune('1'+i)), "cur", 7-i)
	}
	got := (coreService{pool: pool}).inflowSeg(ctx)
	if !strings.Contains(got, "…+2族") {
		t.Fatalf("缺截断计数: %s", got)
	}
	if strings.Count(got, "O100020T@") != 5 {
		t.Fatalf("族数=%d 应=5: %s", strings.Count(got, "O100020T@"), got)
	}
	// 体量序——最大族（7 行）必须在列。
	if !strings.Contains(got, "O100020T@S1:7/0→新生") {
		t.Fatalf("体量序首族缺席: %s", got)
	}
}

// ③零行=「0」如实；读败=「读败」降档不炸帧。
func TestInflowSegEmptyAndReadFail(t *testing.T) {
	pool := testutil.PoolIsolated(t)
	inflowMigrate(t, pool)
	ctx := context.Background()
	c := coreService{pool: pool}
	if got := c.inflowSeg(ctx); got != "0" {
		t.Fatalf("空库=%q want 0", got)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE ops_event RENAME TO ops_event_hidden`); err != nil {
		t.Fatal("改名桩:", err)
	}
	if got := c.inflowSeg(ctx); got != "读败" {
		t.Fatalf("读败=%q want 读败", got)
	}
}

// ④帧集成——selfStateBeat 落 量表/self_state 行含入流衰减段。
func TestSelfStateBeatInflowNote(t *testing.T) {
	pool := testutil.PoolIsolated(t)
	inflowMigrate(t, pool)
	ctx := context.Background()
	inflowEscSeed(t, pool, "O100020F", "SCOPE_F", "prev", 4)
	inflowEscSeed(t, pool, "O100020F", "SCOPE_F", "cur", 2)
	(coreService{pool: pool}).selfStateBeat(ctx)
	var note string
	if err := pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='量表' AND ticket='self_state'
		 ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal("量表行缺席:", err)
	}
	for _, want := range []string{"入流衰减=", "O100020F@SCOPE_F:2/4→+50%"} {
		if !strings.Contains(note, want) {
			t.Fatalf("帧缺 %q: %s", want, note)
		}
	}
}

// ⑤纯件边界——双零族剔除、prev=0∧cur=0 不入列、键超长截断。
func TestInflowDecayTextEdges(t *testing.T) {
	rows := map[string]*inflowDecayRow{
		"zero":  {key: "zero", cur: 0, prev: 0},
		"born":  {key: "born", cur: 1, prev: 0},
		"gone":  {key: "gone", cur: 0, prev: 2},
		"longk": {key: strings.Repeat("k", 80), cur: 3, prev: 1},
	}
	got := inflowDecayText(rows)
	if strings.Contains(got, "zero") {
		t.Fatalf("双零族入列: %s", got)
	}
	for _, want := range []string{"born:1/0→新生", "gone:0/2→绝迹"} {
		if !strings.Contains(got, want) {
			t.Fatalf("缺 %q: %s", want, got)
		}
	}
	// 超长键截断——80k 键行必带省略号且总长受控。
	if !strings.Contains(got, "…") || len(got) > 4*70 {
		t.Fatalf("超长键未截断: len=%d %s", len(got), got)
	}
}
