package hunger

import (
	"context"
	"testing"
)

// O-70090 锚桩（票生命周期闭环三新扫+出生闸）：
// ①落定事实销——无回执票支名含票号落成行在账→close；同支更新
// 落地拒→不销（返修在飞）。②非码支——无 sha 指纹契形回执+证据=
// 在案→close；缺证据=不销。③明杀——P3 超龄 workable 票→机杀挂起
// +升件；挂起窗尽无裁→机杀废案销。④出生闸——同 slug 第二张工单
// 落前改写追行非新立。

func TestDesklifeLandingSweepCloses(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/land-fact-a: 落成销锚", 1)
	// 无回执族——纯落定事实：落成行支名含 desk.id
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落成','', $1)`,
		"落成 支=fix/"+itoa(id)+"-land-fact-a 尖=abcdef1234567890abcdef1234567890abcdef12 merge=ffff00001111——deploy_watch接力"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("落定事实销行=%d want 1", n)
	}
}

func TestDesklifeLandingSweepRejectGuard(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/land-fact-b: 拒守锚", 1)
	br := "fix/" + itoa(id) + "-land-fact-b"
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','落成','', $1)`,
		"落成 支="+br+" 尖=abcdef1234567890abcdef1234567890abcdef12 merge=ffff——列车"); err != nil {
		t.Fatal(err)
	}
	// 同支更新落地拒=返修在飞——不销
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('落地件','落地拒','', $1, now()+interval '1 minute')`,
		"落地拒 支="+br+" 尖=abcdef1234567890abcdef1234567890abcdef12 rc=1 因=stamp_missing"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("返修在飞票被误销=%d want 0", n)
	}
}

func TestDesklifeNonCodeDelivered(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/research-noncode: 调研交付锚", 1)
	// 非码契形回执——无 sha 指纹但证据=在案
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('唤知席','完工','', $1)`,
		"完工回执 O-"+itoa(id)+" 交付=调研报告 证据=docs/research/x.md 实测行在案"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("非码票销行=%d want 1", n)
	}
}

func TestDesklifeNonCodeNoEvidence(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/research-noevi: 无据锚", 1)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('唤知席','完工','', $1)`,
		"完工回执 O-"+itoa(id)+" 交付声称完成 证据栏缺"); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 0 {
		t.Fatalf("无证据票被误销=%d want 0", n)
	}
}

func TestDesklifeLifespanSuspend(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	// P3 票零活动 10d>P3d(7)——机杀挂起+升件
	id := seedDesklifeTicket(t, pool, "工单/stale-p3: 陈票锚 级P3", 10)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	var susp int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event_act a JOIN ops_event e ON e.id=a.id
		 WHERE a.rel=$1 AND a.act='suspend' AND e.note ~ '机杀'`, id).Scan(&susp); err != nil {
		t.Fatal(err)
	}
	if susp != 1 {
		t.Fatalf("机杀挂起 act=%d want 1", susp)
	}
	if n := desklifeEscCount(t, pool, deskLifespanEscClass, itoa(id)); n != 1 {
		t.Fatalf("desk_lifespan 升件=%d want 1", n)
	}
	// 二次拍不重复挂起（机杀史在案）
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	var susp2 int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event_act a WHERE a.rel=$1 AND a.act='suspend'`, id).Scan(&susp2); err != nil {
		t.Fatal(err)
	}
	if susp2 != 1 {
		t.Fatalf("二次拍重复挂起=%d want 1", susp2)
	}
}

func TestDesklifeLifespanAbandon(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	id := seedDesklifeTicket(t, pool, "工单/stale-kill: 废案锚 级P3", 20)
	// 机杀挂起已 80h 前（窗72h尽）——废案销
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('自我','处置','工单',
		   '工单#'||$1||' 挂起条件=裁定——P3级超龄未领机杀候裁（测试） 挂起期限=72h',
		   now()-interval '80 hours')`, itoa(id)); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := desklifeCloseRows(t, pool, id); n != 1 {
		t.Fatalf("废案销行=%d want 1", n)
	}
}

func TestDesklifeLifespanYoungUntouched(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	// P3 票仅 2d 活动——阈下不碰
	id := seedDesklifeTicket(t, pool, "工单/stale-young: 少年锚 级P3", 2)
	if err := s.ProbeDeskLifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event_act a WHERE a.rel=$1 AND a.act IN ('suspend','close')`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("阈下票被误处置=%d want 0", n)
	}
}

func TestTicketBirthGateDedup(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	_ = s
	// 同 slug 第二张工单→改写追行（act=continue 落旧票）非新立
	first := seedDesklifeTicket(t, pool, "工单/birth-gate-dup: 同域锚", 1)
	var id2 int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('处置席','工单','', '工单/birth-gate-dup: 同域锚二次申报') RETURNING id`).Scan(&id2); err != nil {
		t.Fatal(err)
	}
	// 新行应为 处置/自我/接续——desk 视图无第二票
	var ev, seat string
	if err := pool.QueryRow(ctx, `SELECT event,seat FROM ops_event WHERE id=$1`, id2).Scan(&ev, &seat); err != nil {
		t.Fatal(err)
	}
	if ev != "处置" || seat != "自我" {
		t.Fatalf("出生闸改写败 event=%s seat=%s want 处置/自我", ev, seat)
	}
	var cont int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event_act WHERE rel=$1 AND act='continue'`, first).Scan(&cont); err != nil {
		t.Fatal(err)
	}
	if cont != 1 {
		t.Fatalf("追行 act=continue=%d want 1", cont)
	}
	// 异 slug 不受闸
	seedDesklifeTicket(t, pool, "工单/birth-gate-other: 异域锚", 1)
}

func TestTicketBirthGateAnchorDedup(t *testing.T) {
	_, pool := desklifeFixture(t)
	ctx := context.Background()
	// venue 锚同撞——derive 后同域
	seedDesklifeTicket(t, pool, "工单/anchor-a: venue='okx' 首票", 1)
	var id2 int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('唤知席','工单','', '工单/anchor-b: venue=''okx'' 二票') RETURNING id`).Scan(&id2); err != nil {
		t.Fatal(err)
	}
	var ev string
	if err := pool.QueryRow(ctx, `SELECT event FROM ops_event WHERE id=$1`, id2).Scan(&ev); err != nil {
		t.Fatal(err)
	}
	if ev != "处置" {
		t.Fatalf("anchor 撞未拦截 event=%s want 处置", ev)
	}
}

func TestTicketReopenAct(t *testing.T) {
	s, pool := desklifeFixture(t)
	ctx := context.Background()
	_ = s
	id := seedDesklifeTicket(t, pool, "工单/reopen-anchor: 翻盘锚", 1)
	// 销后复开——closed 派生须随 reopen 让位（fin_0341 latest-of 语义）
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('落地件','处置','工单', $1)`,
		"工单#"+itoa(id)+" 销——测试销"); err != nil {
		t.Fatal(err)
	}
	var closed bool
	if err := pool.QueryRow(ctx, `SELECT COALESCE(closed,false) FROM ops_ticket_desk WHERE id=$1`, id).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if !closed {
		t.Fatal("销后未闭")
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('处置席','处置','工单', $1)`,
		"工单#"+itoa(id)+" 复开——误销翻盘测试"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(closed,false) FROM ops_ticket_desk WHERE id=$1`, id).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if closed {
		t.Fatal("复开后仍闭——latest-of 语义败")
	}
}
