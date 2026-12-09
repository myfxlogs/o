package hunger

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// O-99590 锚桩（票桌 open=NULL 隐形+闭合一贯性+销判叙事误中根修）：
// ①ticket_no 臂——O 代票 desk.id≠O 号（#79307↔O-70440 实证 landed+
// 部署毕仍挂开）：回执只载 O-<ticket_no> 旧谓词永不命中→交付实据销/
// 非码交付判/落定事实配对三径同补 ticket_no 键。
// ②note 引证头锚 ^.{0,80}——回执行尾「参照 O-N 先例」散文引证不再
// 充当交付实据（#12643/#17112/#19499 引证误销案族同源面收窄）。
// ③o 前缀支名——fix/o70440-x 现行支名族旧 branchHasNum 只认纯数字
// 段界结构性失明；[oO]? 可选前缀补齐（段界锚防 o170440 长号误中）。
// ④落定事实面收窄 ^(落成|落地 |结案)——列车入列（入队快照非落地）/
// 落地败（合并失败）/落地暂缓皆非落定事实；落地败另入 rejects 面——
// 同支败行新于落成=返修在飞不销（旧径败行尖=字面命中假证成）。
// ⑤ops_act_parse 销/复开/升格界符守卫——「销案先例/已销工单/复开
// 条件/升格上桌先例」名词叙事结构性出局（对照工单#111 销案先例复盘
// →act=close 误销实证；#12643/#15636/#17112/#19499 四起引证误销案）。

// seedOTicket 落一张 ticket='O-<no>' 工单票（O 代票形——desk.id 与
// O 号解耦，view ticket_no 列=substring(ticket) 派生）。
func seedOTicket(t *testing.T, pool *pgxpool.Pool, ticketNo, note string, ageDays float64) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('自我','工单',$1, $2, now()-make_interval(days=>$3)) RETURNING id`,
		"O-"+ticketNo, note, ageDays).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// 案①ticket_no 臂端到端：非码票回执只载 O-<ticket_no>（无 O-<id>/
// 工单#<id>/ticket 列命中）→deskDeliveredSweep 候选面+ticketDeliverable
// 交付判双双经 ticket_no 臂命中→非码销行落。
func TestDesklifeTicketNoArmNonCode(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedOTicket(t, pool, "99011", "工单/o-ticketno: O号回执锚", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('唤知席','完工','O-99011', $1)`,
		"完工回执 O-99011 交付=调研报告 证据=docs/research/o99011.md 实测行在案"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("ticket_no 臂非码销行=%d want 1", n)
	}
}

// 案①负控：回执引证他票 O 号（非本票 ticket_no）→零销行。
func TestDesklifeTicketNoArmOtherNo(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedOTicket(t, pool, "99012", "工单/o-ticketno-neg: 他票引证锚", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('唤知席','完工','O-99999', $1)`,
		"完工回执 O-99999 交付=x 证据=y 在案"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("他票 O 号引证竟销=%d want 0", n)
	}
}

// 案②引证头锚：票号引用沉到 note 80 字外（回执行尾「参照 O-N 先例」
// 散文位）→不充当交付实据零销行；同票号前置（头 80 字内）→照销。
func TestDesklifeCitationHeadAnchor(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	deep := seedOTicket(t, pool, "99013", "工单/cite-deep: 深位引证锚", 1)
	shallow := seedOTicket(t, pool, "99014", "工单/cite-shallow: 头位引证锚", 1)
	// 深位：完工回执族行在案但票号引用在 90 字外——头锚挡
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('唤知席','完工','', $1)`,
		"完工回执 交付=调研 证据=x.md "+strings.Repeat("叙", 90)+" 参照 O-"+itoa(deep)+" 先例复盘"); err != nil {
		t.Fatal(err)
	}
	// 头位对照：同票族引用在 40 字内——头锚放行
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('唤知席','完工','', $1)`,
		"完工回执 O-"+itoa(shallow)+" 交付=调研 证据=y.md 在案"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, deep); n != 0 {
		t.Fatalf("深位引证票被误销=%d want 0", n)
	}
	if n := desklifeCloseRows(t, pool, shallow); n != 1 {
		t.Fatalf("头位引证票销行=%d want 1", n)
	}
}

// 案③o 前缀支名+ticket_no 配对：票 ticket='O-70440'（id≠号），落成行
// 支名=fix/o70440-x（o 前缀无横杠）→ticketNums 经 ticket_no 键收
// '70440'→branchHasNum [oO]? 前缀命中→落定事实销。
func TestDesklifeLandingSweepOBranchTicketNo(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedOTicket(t, pool, "70440", "工单/o-branch-land: o支名落成锚", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落成','', $1)`,
		"落成 支=fix/o70440-fundingprecheck 尖=abcdef1234567890abcdef1234567890abcdef12 merge=ffff00001111——deploy_watch接力"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("o前缀支名落成销行=%d want 1", n)
	}
}

// 案③负控：支名 o 前缀号不撞本票——fix/o79999-x 对 O-70440 票零销。
func TestDesklifeLandingSweepOBranchMiss(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedOTicket(t, pool, "70441", "工单/o-branch-miss: 异支锚", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落成','', $1)`,
		"落成 支=fix/o79999-other 尖=abcdef1234567890abcdef1234567890abcdef12 merge=ffff——列车"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("异支落成竟销=%d want 0", n)
	}
}

// 案④落定事实面收窄：列车入列/落地败/落地暂缓行皆非落定事实——
// 支名含票号也不销；落地败新于落成=返修在飞不销（rejects 面）。
func TestDesklifeLandingSweepNonFacts(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	train := seedOTicket(t, pool, "70450", "工单/train-queue: 入列非落地锚", 1)
	failLater := seedOTicket(t, pool, "70451", "工单/land-fail: 败行守锚", 1)
	deferLater := seedOTicket(t, pool, "70452", "工单/land-defer: 暂缓锚", 1)
	brT := "fix/o70450-train"
	brF := "fix/o70451-fail"
	brD := "fix/o70452-defer"
	// 列车入列——入队快照非落地事实
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"列车入列 支="+brT+" 尖=abcdef1234567890abcdef1234567890abcdef12——排队"); err != nil {
		t.Fatal(err)
	}
	// 落成后落地败（新 ts）——返修在飞不销
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('落地件','落成','', $1, now()-interval '2 hours')`,
		"落成 支="+brF+" 尖=abcdef1234567890abcdef1234567890abcdef12 merge=ffff——列车"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落地败 支="+brF+" 尖=abcdef1234567890abcdef1234567890abcdef12 rc=1 因=merge_conflict"); err != nil {
		t.Fatal(err)
	}
	// 落地暂缓——非落定非拒
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落地','', $1)`,
		"落地暂缓 支="+brD+" 因=check_all窗内master已移——下拍重列"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id   int64
		want int
		name string
	}{{train, 0, "列车入列"}, {failLater, 0, "落地败新于落成"}, {deferLater, 0, "落地暂缓"}} {
		if n := desklifeCloseRows(t, pool, c.id); n != c.want {
			t.Fatalf("%s 票销行=%d want %d", c.name, n, c.want)
		}
	}
}

// 案④对照：落地败在落成之前（旧败新成）→落定事实成立照销——
// rejects 面只挡「败新于成」不挡历史败。
func TestDesklifeLandingSweepOldFailThenLand(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedOTicket(t, pool, "70453", "工单/old-fail: 旧败新成锚", 1)
	br := "fix/o70453-oldfail"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('落地件','落地','', $1, now()-interval '3 hours')`,
		"落地败 支="+br+" 尖=abcdef1234567890abcdef1234567890abcdef12 rc=1 因=stamp_missing"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('落地件','落成','', $1, now()-interval '1 hour')`,
		"落成 支="+br+" 尖=abcdef1234567890abcdef1234567890abcdef12 merge=ffff——列车"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("旧败新成票销行=%d want 1", n)
	}
}

// 案⑤ops_act_parse 界符守卫——名词叙事引证不产生 close/reopen/
// promote act（对照工单#111 销案先例复盘→act=close 误销实证根修）；
// 规范销/复开/升格判词形照产 act（660/660 历史 close+4/4 promote
// 全量重放零回归实证）。
func TestOpsActParseNarrativeCitationGuard(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	_ = s
	id := seedDesklifeTicket(t, pool, "工单/narrative-guard: 叙事引证锚", 1)
	cases := []struct {
		note string
		act  string
	}{
		// 误中族——名词叙事位（判词界符缺席）必须出局
		{"对照工单#" + itoa(id) + " 销案先例复盘——判词边界", "note"},
		{"工单#" + itoa(id) + " 已销工单统计口径——参照", "note"},
		{"工单#" + itoa(id) + " 复开条件研讨——未决", "note"},
		{"工单#" + itoa(id) + " 升格上桌先例汇总——参照", "note"},
		{"工单#" + itoa(id) + " 销票率统计——月度量表", "note"},
		// 规范判词形——界符/行尾在案照产 act
		{"工单#" + itoa(id) + " 销——交付实据销（测试）", "close"},
		{"工单#" + itoa(id) + " 销票——被取代裁定", "close"},
		{"工单#" + itoa(id) + " 已销——口径修正", "close"},
		{"工单#" + itoa(id) + " 销案——验收销号在案", "close"},
		{"工单#" + itoa(id) + " 裁定落+销——业主裁定", "close"},
		{"工单#" + itoa(id) + " 复开——误销翻盘", "reopen"},
		{"工单#" + itoa(id) + " 升格上桌——契形修补", "promote"},
	}
	for i, c := range cases {
		var eid int64
		if err := pool.QueryRow(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES('处置席','处置','工单',$1) RETURNING id`, c.note).Scan(&eid); err != nil {
			t.Fatalf("案%d插入败: %v", i, err)
		}
		var act *string
		if err := pool.QueryRow(ctx,
			`SELECT act FROM ops_event_act WHERE id=$1`, eid).Scan(&act); err != nil {
			t.Fatalf("案%d act 读败: %v", i, err)
		}
		got := ""
		if act != nil {
			got = *act
		}
		if got != c.act {
			t.Fatalf("案%d note=%.40q act=%q want %q", i, c.note, got, c.act)
		}
	}
}
