package hunger

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// O-70330 锚桩（销票免疫闸——dangling 交付拒销+在飞探）：
// ①62622 场景回放——closed 票收口据 sha dangling（不在 master 祖先
// 链∧无 patch 等价）→复开拒销+假闭环升件；②落地据（祖先∥等价）
// →零动作零升件；③open 陈旧据→在飞件升件不复开；④新鲜在飞→不报
// 且不烧 git 判；⑤git 面缺席→整扫零回归；⑥最新据行主张赢——旧
// dangling+新落地=干净（latest-claim 语义防旧账误指控）；⑦真 git
// 机件——临时仓验祖先/patch 等价/cherry-pick 干净判全真径。

// stubDesklifeDangling 覆写 git 注入缝（测试后还原——祖先配对测
// 同例）。landedFn/pickFn 由各案自定义。
func stubDesklifeDangling(t *testing.T, gitOn bool) {
	t.Helper()
	oldGit, oldLanded, oldPick := desklifeGitFn, desklifeLandedFn, desklifePickCleanFn
	desklifeGitFn = func(context.Context) bool { return gitOn }
	t.Cleanup(func() {
		desklifeGitFn, desklifeLandedFn, desklifePickCleanFn = oldGit, oldLanded, oldPick
	})
}

func danglingSha(n int) string { return fmt.Sprintf("%040x", n) }

func TestDesklifeDanglingFakeCloseReopen(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	stubDesklifeDangling(t, true)
	dangling := danglingSha(0xd3117)
	desklifeLandedFn = func(_ context.Context, sha string) (bool, error) {
		return sha == danglingSha(0x62622), nil
	}
	desklifePickCleanFn = func(context.Context, string) (bool, error) { return true, nil }

	// 62622 回放：票+施工收口据 sha=dangling+新近销（72h 窗内）
	id := seedDesklifeTicket(t, pool, "工单/foo-dangle: 某件交付", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工','施工收口',$1,$2,now())`,
		"O-"+itoa(id),
		"[施工收口:O-"+itoa(id)+"] @ sha="+dangling+" 支=docs/x——收口报"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('处置席','处置','工单',$1,now())`,
		"工单#"+itoa(id)+" 销——测试销"); err != nil {
		t.Fatal(err)
	}
	if err := s.deskDanglingSweep(ctx); err != nil {
		t.Fatal(err)
	}
	var reopenN, fakeN int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event_act WHERE rel=$1 AND act='reopen'`, id).Scan(&reopenN); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event IN ('升件','候票','观测') AND esc_class='dangling_fakeclose' AND esc_scope=$1`,
		itoa(id)).Scan(&fakeN); err != nil {
		t.Fatal(err)
	}
	if reopenN != 1 {
		t.Fatalf("dangling 拒销复开 act=%d want 1（62622 场景=拒销）", reopenN)
	}
	if fakeN != 1 {
		t.Fatalf("假闭环升件=%d want 1", fakeN)
	}
	var closed *bool
	if err := pool.QueryRow(ctx,
		`SELECT closed FROM ops_ticket_desk WHERE id=$1`, id).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if closed != nil && *closed {
		t.Fatal("复开后 desk.closed 仍真——latest-of{close,reopen} 应翻回开")
	}
}

func TestDesklifeDanglingLandedClean(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	stubDesklifeDangling(t, true)
	desklifeLandedFn = func(context.Context, string) (bool, error) { return true, nil }
	desklifePickCleanFn = func(context.Context, string) (bool, error) { return true, nil }

	id := seedDesklifeTicket(t, pool, "工单/foo-landed: 某件交付", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工','施工收口',$1,$2,now())`,
		"O-"+itoa(id),
		"[施工收口:O-"+itoa(id)+"] @ sha="+danglingSha(0x1a)+" 支=fix/x——收口报"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('处置席','处置','工单',$1,now())`,
		"工单#"+itoa(id)+" 销——测试销"); err != nil {
		t.Fatal(err)
	}
	if err := s.deskDanglingSweep(ctx); err != nil {
		t.Fatal(err)
	}
	for _, class := range []string{"dangling_fakeclose", "dangling_inflight"} {
		if n := desklifeEscCount(t, pool, class, itoa(id)); n != 0 {
			t.Fatalf("%s 升件=%d want 0（据 sha 落地=交付在案零指控）", class, n)
		}
	}
	var reopenN int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event_act WHERE rel=$1 AND act='reopen'`, id).Scan(&reopenN); err != nil {
		t.Fatal(err)
	}
	if reopenN != 0 {
		t.Fatalf("落地票误复开=%d want 0", reopenN)
	}
}

func TestDesklifeDanglingInflightStale(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	stubDesklifeDangling(t, true)
	stamp := danglingSha(0x57ab) // check-green 戳兜底支（无支尖键据行）
	desklifeLandedFn = func(context.Context, string) (bool, error) { return false, nil }
	desklifePickCleanFn = func(context.Context, string) (bool, error) { return false, nil }

	id := seedDesklifeTicket(t, pool, "工单/foo-stale: 某件交付", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工','完工','',$1,$2)`,
		"完工回执 O-"+itoa(id)+" 戳=check-green-"+stamp+"——完工", time.Now().Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.deskDanglingSweep(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeEscCount(t, pool, "dangling_inflight", itoa(id)); n != 1 {
		t.Fatalf("陈旧在飞升件=%d want 1（戳兜底支+>24h）", n)
	}
	var reopenN int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event_act WHERE rel=$1 AND act='reopen'`, id).Scan(&reopenN); err != nil {
		t.Fatal(err)
	}
	if reopenN != 0 {
		t.Fatalf("在飞票误复开=%d want 0（未销票不动）", reopenN)
	}
	if n := desklifeEscCount(t, pool, "dangling_fakeclose", itoa(id)); n != 0 {
		t.Fatalf("假闭环升件=%d want 0（未销≠假闭环）", n)
	}
}

func TestDesklifeDanglingInflightFresh(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	stubDesklifeDangling(t, true)
	called := false
	desklifeLandedFn = func(context.Context, string) (bool, error) {
		called = true
		return false, nil
	}
	desklifePickCleanFn = func(context.Context, string) (bool, error) { return true, nil }

	id := seedDesklifeTicket(t, pool, "工单/foo-fresh: 某件交付", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工','施工收口',$1,$2,now())`,
		"O-"+itoa(id),
		"[施工收口:O-"+itoa(id)+"] @ sha="+danglingSha(0xf05)+" 支=fix/x——收口报"); err != nil {
		t.Fatal(err)
	}
	if err := s.deskDanglingSweep(ctx); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("新鲜在飞（<24h）仍烧 git 落地判——正常管道窗应先裁")
	}
	for _, class := range []string{"dangling_inflight", "dangling_fakeclose"} {
		if n := desklifeEscCount(t, pool, class, itoa(id)); n != 0 {
			t.Fatalf("%s 升件=%d want 0（新鲜在飞=管道窗不报）", class, n)
		}
	}
}

func TestDesklifeDanglingGitAbsent(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	stubDesklifeDangling(t, false)
	called := false
	desklifeLandedFn = func(context.Context, string) (bool, error) {
		called = true
		return false, nil
	}
	id := seedDesklifeTicket(t, pool, "工单/foo-nogit: 某件交付", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('施工','施工收口',$1,$2,now())`,
		"O-"+itoa(id),
		"[施工收口:O-"+itoa(id)+"] @ sha="+danglingSha(0x666)+" 支=fix/x——收口报"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('处置席','处置','工单',$1,now())`,
		"工单#"+itoa(id)+" 销——测试销"); err != nil {
		t.Fatal(err)
	}
	if err := s.deskDanglingSweep(ctx); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("git 面缺席 landed 判仍被调用——容器径应整扫秒回")
	}
	for _, class := range []string{"dangling_inflight", "dangling_fakeclose"} {
		if n := desklifeEscCount(t, pool, class, itoa(id)); n != 0 {
			t.Fatalf("%s 升件=%d want 0（git 缺席零回归）", class, n)
		}
	}
}

// TestDesklifeDanglingLatestClaimWins 最新据行主张赢：旧 dangling
// 收口据+新落地收口据+已销——最新主张落地=交付在案，旧账 dangling
// 不误指控（latest-claim 语义——防历史尝试残留误杀）。
func TestDesklifeDanglingLatestClaimWins(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	stubDesklifeDangling(t, true)
	oldSha, newSha := danglingSha(0x1d), danglingSha(0x2d)
	desklifeLandedFn = func(_ context.Context, sha string) (bool, error) {
		return sha == newSha, nil
	}
	desklifePickCleanFn = func(context.Context, string) (bool, error) { return true, nil }

	id := seedDesklifeTicket(t, pool, "工单/foo-latest: 某件交付", 1)
	for i, sha := range []string{oldSha, newSha} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note,ts)
			 VALUES('施工','施工收口',$1,$2,$3)`,
			"O-"+itoa(id),
			"[施工收口:O-"+itoa(id)+"] @ sha="+sha+" 支=fix/x——收口报",
			time.Now().Add(-time.Duration(2-i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('处置席','处置','工单',$1,now())`,
		"工单#"+itoa(id)+" 销——测试销"); err != nil {
		t.Fatal(err)
	}
	if err := s.deskDanglingSweep(ctx); err != nil {
		t.Fatal(err)
	}
	for _, class := range []string{"dangling_inflight", "dangling_fakeclose"} {
		if n := desklifeEscCount(t, pool, class, itoa(id)); n != 0 {
			t.Fatalf("%s 升件=%d want 0（最新主张落地=旧 dangling 不指控）", class, n)
		}
	}
}

// TestDesklifeDanglingNonDeliverVerdict 非交付判词豁免（全账假阳
// 实证补径）：closed 票收口据 sha dangling 但末次销 verdict 首句
// 判非交付（留种/误诊判废/幻票重立）=销票本不主张 git 交付——检出
// 免检零升件零复开；交付判词对照组照常检出。
func TestDesklifeDanglingNonDeliverVerdict(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	stubDesklifeDangling(t, true)
	dangling := danglingSha(0xd3117)
	desklifeLandedFn = func(context.Context, string) (bool, error) { return false, nil }
	desklifePickCleanFn = func(context.Context, string) (bool, error) { return true, nil }

	verdicts := []struct {
		name    string
		verdict string
		wantHit bool
	}{
		{"留种判词=O-25524 实证形", "策略面留种——dir族死刑审查归机器生命周期裁域,idea在账开闸自续", false},
		{"误诊判废=O-35179 实证形", "误诊立票:票据「孤儿腿幻影」为假命题,支判废不并;语义保留另案重开", false},
		{"幻票重立=O-46775 实证形", "幻票形重立为工单#46878", false},
		{"已被覆盖判词", "已被O-70210覆盖;2026-12-06业主令外部清零以0交回", false},
		{"交付判词对照=照常检出", "落成闭环(直部署 ff合master在案)", true},
		{"交付实据销对照=照常检出", "交付实据销（契形回执/处置@sha 在案+尖为master/部署祖先——desklife全域版）", true},
	}
	for i, c := range verdicts {
		// ASCII 唯一 slug——出生闸同域去重：CJK 名会截断成同 slug
		// foo-vd- 致后票被并入前票接续行（非工单行=检出天然跳过）。
		id := seedDesklifeTicket(t, pool, fmt.Sprintf("工单/foo-vd-%d: %s", i, c.name), 1)
		if _, err := pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note,ts)
			 VALUES('施工','施工收口',$1,$2,now())`,
			"O-"+itoa(id),
			"[施工收口:O-"+itoa(id)+"] @ sha="+dangling+" 支=fix/x——收口报"); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note,ts)
			 VALUES('落地件','处置','工单',$1,now())`,
			"工单#"+itoa(id)+" 销——"+c.verdict); err != nil {
			t.Fatal(err)
		}
		if err := s.deskDanglingSweep(ctx); err != nil {
			t.Fatal(err)
		}
		fakeN := desklifeEscCount(t, pool, "dangling_fakeclose", itoa(id))
		reopenN := 0
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM ops_event_act WHERE rel=$1 AND act='reopen'`, id).Scan(&reopenN); err != nil {
			t.Fatal(err)
		}
		if c.wantHit {
			if fakeN != 1 || reopenN != 1 {
				t.Fatalf("%s: 交付判词应检出 fakeclose=%d reopen=%d want 1/1", c.name, fakeN, reopenN)
			}
		} else if fakeN != 0 || reopenN != 0 {
			t.Fatalf("%s: 非交付判词误检出 fakeclose=%d reopen=%d want 0/0", c.name, fakeN, reopenN)
		}
	}
}

// TestDesklifeDanglingRealGit 真 git 机件验收（host-only——git 缺席
// skip）：临时仓验 defaultDesklifeLanded 祖先/patch 等价/票锚等价/
// 内容等价/unresolvable 五分支 + defaultDesklifePickClean 干净/冲突
// 两分支——62622 实证形（cherry-pick 移位同 patch）+O-70330 全账假阳
// 实证形（rebase 上下文漂移/跳号改名/合前支尖同票异 sha）全真径覆盖。
func TestDesklifeDanglingRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git 缺席——真机件验收跳过")
	}
	dir := t.TempDir()
	oldRepo := desklifeRepo
	desklifeRepo = dir
	t.Cleanup(func() { desklifeRepo = oldRepo })
	g := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	ctx := context.Background()
	g("init", "-b", "master", "-q")
	g("config", "user.email", "t@t")
	g("config", "user.name", "t")
	commitFile := func(name, content string) string {
		if err := os.WriteFile(dir+"/"+name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		g("add", name)
		g("commit", "-qm", "c-"+name)
		return g("rev-parse", "HEAD")
	}
	base := commitFile("base.txt", "base\n")
	landed := commitFile("landed.txt", "landed\n") // 直落 master=祖先径
	// 62622 形：side 支交付 commit→master cherry-pick 同 patch 新
	// sha（原 sha dangling 但 patch 等价=非假闭环）。
	g("checkout", "-qb", "side", base)
	sideTip := commitFile("deliver.txt", "deliver-62622\n")
	g("checkout", "-q", "master")
	g("cherry-pick", "--no-edit", sideTip)
	// dangling：side2 支独有 commit 永不落（无 patch 等价）。
	g("checkout", "-qb", "side2", base)
	dangling := commitFile("lost.txt", "lost\n")
	g("checkout", "-q", "master")
	// 冲突面：master 与 side3 同改 base.txt 异文。
	g("checkout", "-qb", "side3", base)
	if err := os.WriteFile(dir+"/base.txt", []byte("side-line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "base.txt")
	g("commit", "-qm", "c-side3")
	conflictTip := g("rev-parse", "HEAD")
	g("checkout", "-q", "master")
	if err := os.WriteFile(dir+"/base.txt", []byte("master-line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "base.txt")
	g("commit", "-qm", "c-master-conflict")

	// —— 内容等价面夹具（O-70330 全账假阳实证补径）——
	// ①M 档 rebase 上下文漂移：side4 与 master 同改 list.txt 异位
	// 两加→cherry-pick 净合但 context 漂移 patch-id 异；side4Tip
	// dangling 而 added-line 面在 master 现行文件在案=内容判 landed。
	g("checkout", "-q", "master")
	listBase := commitFile("list.txt", "alpha-line-001\nbeta-line-002\ngamma-line-003\ndelta-line-004\n")
	g("checkout", "-qb", "side4", listBase)
	if err := os.WriteFile(dir+"/list.txt", []byte("alpha-line-001\nbeta-line-002\nNEW-distinctive-entry-777\ngamma-line-003\ndelta-line-004\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "list.txt")
	g("commit", "-qm", "c-side4")
	side4Tip := g("rev-parse", "HEAD")
	g("checkout", "-q", "master")
	if err := os.WriteFile(dir+"/list.txt", []byte("alpha-line-001\nbeta-line-002\ngamma-line-003\nOTHER-distinctive-entry-888\ndelta-line-004\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "list.txt")
	g("commit", "-qm", "c-master-list")
	g("cherry-pick", "--no-edit", side4Tip) // 净合——两加异位不冲突
	// ②跳号改名：side5 加 mig_0100，master 加 mig_0200 同体异号——
	// blob 异、distinctive 行覆盖≥0.6=A 档行覆盖判 landed。
	g("checkout", "-qb", "side5", listBase)
	migBody := func(n string) string {
		return "-- migration " + n + " foo bar baz qux distinctive header line\n" +
			"CREATE TABLE foo_items (\n" +
			"  item_id bigint primary key,\n" +
			"  item_note text not null,\n" +
			"  item_state text default 'active' not null,\n" +
			"  created_at timestamptz default now()\n" +
			");\n-- end migration " + n + "\n"
	}
	if err := os.WriteFile(dir+"/mig_0100_foo.sql", []byte(migBody("0100")), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "mig_0100_foo.sql")
	g("commit", "-qm", "c-side5")
	renumClaim := g("rev-parse", "HEAD")
	g("checkout", "-q", "master")
	if err := os.WriteFile(dir+"/mig_0200_foo.sql", []byte(migBody("0200")), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "mig_0200_foo.sql")
	g("commit", "-qm", "c-master-mig")
	// ③票锚等价（O-70330 全账 9/9 实证主补径）：side6 subject 带
	// 票号 O-70330——master 上同票异 sha 落地件（landq 重并形）同
	// 路径异内容：blob/行面双失明而文件集交叠=票锚判 landed；side7
	// 同票号但 master 落地件文件集不相交=票锚交叠 0 让位内容径判
	// dangling。
	g("checkout", "-qb", "side6", listBase)
	if err := os.WriteFile(dir+"/anchored.txt", []byte("anchor-deliver-70330\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "anchored.txt")
	g("commit", "-qm", "[工单:O-70330] anchored deliver")
	anchoredTip := g("rev-parse", "HEAD")
	g("checkout", "-q", "master")
	if err := os.WriteFile(dir+"/anchored.txt", []byte("anchor-deliver-70330-landed-variant\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "anchored.txt")
	g("commit", "-qm", "[工单:O-70330] anchored deliver landed")
	g("checkout", "-qb", "side7", listBase)
	if err := os.WriteFile(dir+"/badanchored.txt", []byte("bad-anchor-content-999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "badanchored.txt")
	g("commit", "-qm", "[工单:O-70331] bad anchored deliver")
	badAnchored := g("rev-parse", "HEAD")
	g("checkout", "-q", "master")
	if err := os.WriteFile(dir+"/unrelated_70331.txt", []byte("unrelated-70331\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "unrelated_70331.txt")
	g("commit", "-qm", "[工单:O-70331] unrelated landed work")
	g("checkout", "-q", "master")

	cases := []struct {
		sha    string
		landed bool
		note   string
	}{
		{landed, true, "master 直落=祖先径"},
		{sideTip, true, "62622 形=patch 等价（cherry-pick 移位）"},
		{side4Tip, true, "rebase 上下文漂移=M 档 added-line 内容判"},
		{renumClaim, true, "跳号改名=A 档 distinctive 行覆盖判"},
		{anchoredTip, true, "票锚等价=同票异 sha 文件集交叠"},
		{badAnchored, false, "票锚候选文件集不相交=交叠 0 落内容径判否"},
		{dangling, false, "独有 commit 无等价=dangling"},
		{strings.Repeat("0", 40), false, "sha 不在对象库=provable dangling"},
	}
	for _, c := range cases {
		got, err := defaultDesklifeLanded(ctx, c.sha)
		if err != nil {
			t.Fatalf("%s: landed 判上抛: %v", c.note, err)
		}
		if got != c.landed {
			t.Fatalf("%s: landed=%v want %v", c.note, got, c.landed)
		}
	}
	clean, err := defaultDesklifePickClean(ctx, sideTip)
	if err != nil || !clean {
		t.Fatalf("sideTip cherry-pick 干净判=%v err=%v want true", clean, err)
	}
	conflicted, err := defaultDesklifePickClean(ctx, conflictTip)
	if err != nil {
		t.Fatalf("conflictTip 干净判上抛: %v", err)
	}
	if conflicted {
		t.Fatal("同文件异文 commit 干净判=true want false（merge-tree 冲突面）")
	}
}
