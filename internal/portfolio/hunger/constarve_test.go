package hunger

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-69700 锚桩（在制死亡判官——五连判全中→construction_starved 升件
// +construction_wip 全景量表常态帧）：
// ①全中树→升件行载 明细（树名/票号/sha/龄）+量表行在制/活性/疑死/最老龄；
// ②活性四面隔离——busy进程/绿戳/.mode起跑件/已推/票龄新事件 各别单独
//   救活不升件；③commit龄未超阈不判死；④祖先树不入在制集；
// ⑤24h 去重窗内重拍不重升；⑥票号提取 batch 多票/无票号边界。

func constarveFixture(t *testing.T) (*Sensor, *pgxpool.Pool) {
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

func constarveWT(path, branch, sha string, ageH float64) constWorktree {
	return constWorktree{
		Path: path, Head: sha, Branch: branch,
		CommitTS: time.Now().Add(-time.Duration(ageH * float64(time.Hour))).Unix(),
	}
}

// constarveStubs 全注入缝覆写（defer 还原——包内串行无竞）。
// docsOnly 集=判 docs-only 的 sha 集（缺省全非 docs——五连判照走）。
func constarveStubs(wts []constWorktree, anc map[string]bool,
	pushed map[string]bool, busy map[string]bool,
	stamp map[string][2]bool, docsOnly map[string]bool) func() {
	ow, oa, or, op, os, od, oh := constarveWorktreesFn, constarveAncestorFn,
		constarveRemoteFn, constarveProcFn, constarveStampFn, constarveDocsOnlyFn,
		constarveHostFn
	constarveHostFn = func(context.Context) bool { return true } // 测试宿主恒能力在场
	constarveWorktreesFn = func(context.Context) ([]constWorktree, error) { return wts, nil }
	constarveAncestorFn = func(_ context.Context, sha string) (bool, error) {
		return anc[sha], nil
	}
	constarveRemoteFn = func(_ context.Context, wt constWorktree) (bool, error) {
		return pushed[wt.Head], nil
	}
	constarveProcFn = func(context.Context) (map[string]bool, error) { return busy, nil }
	constarveStampFn = func(sha string) (bool, bool) {
		v, ok := stamp[sha]
		if !ok {
			return false, false
		}
		return v[0], v[1]
	}
	constarveDocsOnlyFn = func(_ context.Context, sha string) (bool, error) {
		return docsOnly[sha], nil
	}
	return func() {
		constarveWorktreesFn, constarveAncestorFn, constarveRemoteFn,
			constarveProcFn, constarveStampFn, constarveDocsOnlyFn, constarveHostFn =
			ow, oa, or, op, os, od, oh
	}
}

func constarveRows(t *testing.T, pool *pgxpool.Pool, event, ticket string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT note FROM ops_event WHERE event=$1 AND ticket=$2 ORDER BY id`, event, ticket)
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

func constarveSeedTicket(t *testing.T, pool *pgxpool.Pool, ticket, event string, ageH float64) {
	t.Helper()
	// sem_gate 钉：接票 note 须 [接票:O-% 形（fin_0262 在册面）。
	note := "constarve锚测"
	if event == "接票" {
		note = "[接票:" + ticket + "] constarve锚测"
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工席',$1,$2,$3,$4)`,
		event, ticket, note, time.Now().Add(-time.Duration(ageH*float64(time.Hour)))); err != nil {
		t.Fatal(err)
	}
}

func TestConstarveDeadEscalates(t *testing.T) {
	s, pool := constarveFixture(t)
	ctx := context.Background()
	sha := strings.Repeat("a", 40)
	wt := constarveWT("/opt/o-wt/69700-constarve", "feat/69700-constarve", sha, 9)
	restore := constarveStubs([]constWorktree{wt},
		map[string]bool{sha: false}, // 非祖先=在制
		map[string]bool{sha: false}, // 未推
		map[string]bool{},           // 无 check_all 进程
		map[string][2]bool{},        // 无戳无起跑件
		map[string]bool{})           // 非 docs-only
	defer restore()

	if err := s.ProbeConstructionStarve(ctx); err != nil {
		t.Fatalf("拍1败: %v", err)
	}
	esc := constarveRows(t, pool, "候票", "")
	var hit string
	for _, n := range esc {
		if strings.Contains(n, "construction_starved") {
			hit = n
		}
	}
	if hit == "" {
		t.Fatalf("construction_starved 升件缺: %v", esc)
	}
	for _, want := range []string{"69700-constarve", "O-69700", sha[:12], "9.0"} {
		if !strings.Contains(hit, want) {
			t.Fatalf("升件 note 缺载 %q: %s", want, hit)
		}
	}
	pan := constarveRows(t, pool, "量表", constarvePanTkt)
	if len(pan) != 1 || !strings.Contains(pan[0], "在制worktree=1") ||
		!strings.Contains(pan[0], "疑死=1") || !strings.Contains(pan[0], "最老在制龄=9.0") {
		t.Fatalf("全景量表帧不符: %v", pan)
	}

	// ②24h 去重窗内重拍不重升（票抑闸/窗内未销去重同族例）
	if err := s.ProbeConstructionStarve(ctx); err != nil {
		t.Fatalf("拍2败: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE esc_scope='construction_starved'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("去重窗内重升行数=%d", n)
	}
	// 量表常态帧每拍一行（自观面非仅病时帧）
	if got := len(constarveRows(t, pool, "量表", constarvePanTkt)); got != 2 {
		t.Fatalf("量表帧拍数=%d", got)
	}
}

func TestConstarveAliveFaces(t *testing.T) {
	s, pool := constarveFixture(t)
	ctx := context.Background()
	sha := strings.Repeat("b", 40)
	base := constarveWT("/opt/o-wt/deadbeef-x", "feat/61000-x", sha, 9)

	// 五活性面各别单树——任一面活即不判死（防伪火逐面实证）。
	cases := []struct {
		name  string
		busy  map[string]bool
		stamp map[string][2]bool
		push  bool
		seed  func(t *testing.T)
	}{
		{"check_all进程在树", map[string]bool{"/opt/o-wt/deadbeef-x": true}, nil, false, nil},
		{"check_all进程在树子径", map[string]bool{"/opt/o-wt/deadbeef-x/scripts": true}, nil, false, nil},
		{"绿戳在", nil, map[string][2]bool{sha: {true, false}}, false, nil},
		{"mode起跑件在", nil, map[string][2]bool{sha: {false, true}}, false, nil},
		{"支尖已推", nil, nil, true, nil},
		{"票龄新事件", nil, nil, false, func(t *testing.T) {
			constarveSeedTicket(t, pool, "O-61000", "接票", 1)
		}},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.seed != nil {
				c.seed(t)
			}
			restore := constarveStubs([]constWorktree{base},
				map[string]bool{sha: false}, map[string]bool{sha: c.push},
				c.busy, c.stamp, map[string]bool{})
			defer restore()
			if err := s.ProbeConstructionStarve(ctx); err != nil {
				t.Fatalf("案%d %s 拍败: %v", i, c.name, err)
			}
		})
	}
	// 全部活性面齐=零升件（票龄新事件案种子跨子测共享——后案票仍活，
	// 但其余案各自活性面已隔离；终验=累计升件数=0 由下方死树对照钉）。
	var escN int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE esc_scope='construction_starved'`).Scan(&escN); err != nil {
		t.Fatal(err)
	}
	if escN != 0 {
		t.Fatalf("活性面误升件行数=%d", escN)
	}
}

func TestConstarveBoundaries(t *testing.T) {
	s, pool := constarveFixture(t)
	ctx := context.Background()
	shaOld := strings.Repeat("c", 40)
	shaYoung := strings.Repeat("d", 40)
	shaAnc := strings.Repeat("e", 40)
	shaDocs := strings.Repeat("f", 40)
	deadWT := constarveWT("/opt/o-wt/old-x", "feat/62000-old", shaOld, 9)
	youngWT := constarveWT("/opt/o-wt/young-x", "feat/63000-young", shaYoung, 1)
	ancWT := constarveWT("/opt/o", "", shaAnc, 99)                        // 主树/master 尖=祖先
	docsWT := constarveWT("/opt/o-wt/docs-x", "docs/64000-x", shaDocs, 9) // docs-only 免死判
	restore := constarveStubs(
		[]constWorktree{deadWT, youngWT, ancWT, docsWT},
		map[string]bool{shaOld: false, shaYoung: false, shaAnc: true, shaDocs: false},
		map[string]bool{}, map[string]bool{}, map[string][2]bool{},
		map[string]bool{shaDocs: true})
	defer restore()

	if err := s.ProbeConstructionStarve(ctx); err != nil {
		t.Fatalf("拍败: %v", err)
	}
	// 量表：在制=3（祖先树滤除）疑死=1（老树）活性=1（嫩树）免验docs=1
	pan := constarveRows(t, pool, "量表", constarvePanTkt)
	if len(pan) != 1 || !strings.Contains(pan[0], "在制worktree=3") ||
		!strings.Contains(pan[0], "疑死=1") || !strings.Contains(pan[0], "活性=1") ||
		!strings.Contains(pan[0], "免验docs=1") {
		t.Fatalf("全景量表分界不符: %v", pan)
	}
	esc := constarveRows(t, pool, "候票", "")
	found := false
	for _, n := range esc {
		if strings.Contains(n, "construction_starved") {
			found = true
			if strings.Contains(n, "young-x") || strings.Contains(n, "62000-young") ||
				strings.Contains(n, "docs-x") || strings.Contains(n, "64000") {
				t.Fatalf("未超龄/docs-only 树误判死: %s", n)
			}
		}
	}
	if !found {
		t.Fatal("超龄死树未升件")
	}
}

func TestConstarveTicketExtract(t *testing.T) {
	// batch 多票+树名兜底+无票号三边界（纯函数面）。
	got := constBranchTickets("feat/batch-59415-59440-55772-56150", "/opt/o-wt/batch-59415-59440-55772-56150")
	want := []string{"O-55772", "O-56150", "O-59415", "O-59440"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("batch 票号提取=%v want=%v", got, want)
	}
	got = constBranchTickets("", "/opt/o-wt/69700-constarve")
	if len(got) != 1 || got[0] != "O-69700" {
		t.Fatalf("detached 树名提取=%v", got)
	}
	got = constBranchTickets("chore/no-ticket", "/tmp/scratch-xyz")
	if len(got) != 0 {
		t.Fatalf("无票号树应空集: %v", got)
	}
}

func TestConstarveHostGate(t *testing.T) {
	// 宿主能力闸：证据域缺席宿主（o-core 容器面）静默让位零写——
	// intakecap #68720 同病防再犯（git/仓面不在场=非探针病不刷败账）。
	s, pool := constarveFixture(t)
	ctx := context.Background()
	oh := constarveHostFn
	constarveHostFn = func(context.Context) bool { return false }
	defer func() { constarveHostFn = oh }()

	if err := s.ProbeConstructionStarve(ctx); err != nil {
		t.Fatalf("宿主缺席应静默让位非上抛: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='construction_wip'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("宿主缺席不应落任何行: %d", n)
	}
}

func TestConstarveThresholdFailClosed(t *testing.T) {
	s, pool := constarveFixture(t)
	ctx := context.Background()
	oh := constarveHostFn
	constarveHostFn = func(context.Context) bool { return true }
	defer func() { constarveHostFn = oh }()
	// 阈键坏值→fail-closed 上抛（dispstarve 同族约定）。
	if _, err := pool.Exec(ctx,
		`UPDATE app_config SET value='-1' WHERE key='dm.hunger.constarve_hours'`); err != nil {
		t.Fatal(err)
	}
	if err := s.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeConstructionStarve(ctx); err == nil {
		t.Fatal("阈非正应 fail-closed 上抛")
	}
}
