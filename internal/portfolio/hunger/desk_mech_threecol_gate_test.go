package hunger

// desk_mech_threecol_gate_test.go —— 工单#53450/fin_0341 立案闸锚：
// 机制类票（note 命中 修法∨机制）缺 修法候选/被否/取舍 三词任一=
// rank NULL、dispatchable IS NOT TRUE；三词齐=可派；非机制票不受闸。
// workable 照真不藏账（fin_0212 证锚硬径同语义）。

import (
	"context"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func seedMechGateTicket(t *testing.T, pool *pgxpool.Pool, note string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('自我','工单','', $1) RETURNING id`,
		note+"——证=fixture-53450").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func mechGateDesk(t *testing.T, pool *pgxpool.Pool, id int64) (workable bool, disp *bool, rank *int64) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`SELECT workable, dispatchable, dispatch_rank FROM ops_ticket_desk WHERE id=$1`, id).
		Scan(&workable, &disp, &rank); err != nil {
		t.Fatal(err)
	}
	return workable, disp, rank
}

func assertMechGateBlocked(t *testing.T, pool *pgxpool.Pool, id int64, label string) {
	t.Helper()
	workable, disp, rank := assertMechGateRow(t, pool, id)
	if !workable {
		t.Fatalf("%s workable=false——闸只挡派发不藏票", label)
	}
	if disp != nil && *disp {
		t.Fatalf("%s dispatchable=true——缺栏机制票漏入派发池", label)
	}
	if rank != nil {
		t.Fatalf("%s dispatch_rank=%d——缺栏机制票应 rank NULL", label, *rank)
	}
}

func assertMechGateRow(t *testing.T, pool *pgxpool.Pool, id int64) (bool, *bool, *int64) {
	t.Helper()
	return mechGateDesk(t, pool, id)
}

func TestDeskMechThreeColGate(t *testing.T) {
	_, pool := desklifeFixture(t)

	badAll := seedMechGateTicket(t, pool, "工单/mech-gate-bad: 某机制件单修法直装")
	badPart := seedMechGateTicket(t, pool, "工单/mech-gate-part: 某机制件——修法候选=甲/乙 被否方案=丙")
	badWord := seedMechGateTicket(t, pool, "工单/mech-gate-word: 某件机制——修法候选=甲/乙 被否方案=丙") // 缺取舍
	good := seedMechGateTicket(t, pool, "工单/mech-gate-good: 某机制件——修法候选=甲/乙 被否方案=丙 取舍=甲")
	plain := seedMechGateTicket(t, pool, "工单/plain-pipeline: 某管道件")

	for _, id := range []int64{badAll, badPart, badWord} {
		assertMechGateBlocked(t, pool, id, "票#"+strconv.FormatInt(id, 10))
	}

	workable, disp, rank := assertMechGateRow(t, pool, good)
	if !workable || disp == nil || !*disp || rank == nil {
		t.Fatalf("三栏齐机制票应可派: workable=%v disp=%v rank=%v", workable, disp, rank)
	}
	workable, disp, rank = assertMechGateRow(t, pool, plain)
	if !workable || disp == nil || !*disp || rank == nil {
		t.Fatalf("非机制票不受三栏闸: workable=%v disp=%v rank=%v", workable, disp, rank)
	}
}
