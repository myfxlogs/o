package notify

import (
	"context"
	"strings"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestEventPushOffNoSend 开关缺/false→零发（fail-closed 静默锚）。
func TestEventPushOffNoSend(t *testing.T) {
	f := &fakeSender{}
	e := NewEventPush(nil, f, func() string { return "oc_x" }, func() bool { return false })
	_ = e.Scan(context.Background())
	if len(f.sent) != 0 {
		t.Fatalf("off 应零发 got=%v", f.sent)
	}
}

// TestEventPushDedup 同 key 一键一推——重注入不重复。
func TestEventPushDedup(t *testing.T) {
	f := &fakeSender{}
	e := NewEventPush(nil, f, func() string { return "oc_x" }, func() bool { return true })
	ctx := context.Background()
	e.push(ctx, "opened:1", "开仓 BTC-USDT-SWAP")
	e.push(ctx, "opened:1", "开仓 BTC-USDT-SWAP")
	if len(f.sent) != 1 || !strings.Contains(f.sent[0], "[经营事件]") {
		t.Fatalf("去重推=%v", f.sent)
	}
}

// TestEventPushSimdrillFiltered 工单#13304：simdrill 胞(template_ref='simdrill:%')
// 开平仓不入经营推送；真策略行照推——两谓词同面双证。
func TestEventPushSimdrillFiltered(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	mk := func(tmpl string) int64 {
		var sid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
			VALUES('BTC-USDT-SWAP',$1,'live',50,'okx') RETURNING id`, tmpl).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		var eid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
			VALUES($1,'BTC-USDT-SWAP',50,'closed') RETURNING id`, sid).Scan(&eid); err != nil {
			t.Fatal(err)
		}
		return eid
	}
	eSim := mk("simdrill:cell:funding-hedge@okx/short_perp_long_spot#usd=50")
	eReal := mk("funding-hedge")
	for _, eid := range []int64{eSim, eReal} {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
			SELECT $1,strategy_ref,'BTC-USDT-SWAP',50 FROM fin_execution WHERE id=$1`, eid); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeSender{}
	e := NewEventPush(pool, f, func() string { return "oc_x" }, func() bool { return true })
	e.pushOpened(ctx)
	if len(f.sent) != 1 {
		t.Fatalf("演习滤后应余 1 推 got=%v", f.sent)
	}
	e.pushClosed(ctx) // 未关——不产推
	if len(f.sent) != 1 {
		t.Fatalf("open 件未关 pushClosed 应零推 got=%v", f.sent)
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_position SET closed_at=now(),settled_amount=1.0,settled_ccy='USDT',settled_at=now()`); err != nil {
		t.Fatal(err)
	}
	e.pushClosed(ctx)
	if len(f.sent) != 2 {
		t.Fatalf("真平仓应再推 1 got=%v", f.sent)
	}
}

// TestEventPushBotCovered 手动bot#1零报劈回补——fin_bot_order 拉起/停翻帧
// 入经营推送（fin_0227 触发器同事务 NOTIFY 供面+查询面双锚）。
func TestEventPushBotCovered(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	var bid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_bot_order(inst_id,algo_id,params)
		VALUES('BTC-USDT','algo-t1','{"quoteSz":"100"}') RETURNING id`).Scan(&bid); err != nil {
		t.Fatal(err)
	}
	f := &fakeSender{}
	e := NewEventPush(pool, f, func() string { return "oc_x" }, func() bool { return true })
	e.pushBotOpened(ctx)
	if len(f.sent) != 1 || !strings.Contains(f.sent[0], "网格开仓") || !strings.Contains(f.sent[0], "BTC") {
		t.Fatalf("bot 拉起应推网格开仓 got=%v", f.sent)
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_bot_order SET state='stopped',stopped_at=now() WHERE id=$1`, bid); err != nil {
		t.Fatal(err)
	}
	e.pushBotStopped(ctx)
	if len(f.sent) != 2 || !strings.Contains(f.sent[1], "网格收单") {
		t.Fatalf("bot 停应推网格收单 got=%v", f.sent)
	}
}

// TestPushClosedWaitsSettle O-53410：平仓腿未齐（settled_at=NULL 在
// 延迟窗）不推假净——settled 落位后才推且净额=实现合计（仓#190 报
// +0.0000 假净病灶报径锚）。
func TestPushClosedWaitsSettle(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	var eid, pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('COAI-USDT-SWAP',50,'closed') RETURNING id`).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,closed_at)
		VALUES($1,'COAI-USDT-SWAP',50,now()) RETURNING id`, eid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	f := &fakeSender{}
	e := NewEventPush(pool, f, func() string { return "oc_x" }, func() bool { return true })
	e.pushClosed(ctx)
	if len(f.sent) != 0 {
		t.Fatalf("未结仓（settled_at NULL）平仓报应零推 got=%v", f.sent)
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_position
		SET settled_amount=-7.4944,settled_ccy='USDT',settled_at=now() WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	e.pushClosed(ctx)
	if len(f.sent) != 1 || !strings.Contains(f.sent[0], "-7.4944") {
		t.Fatalf("settled 落位应推净额=合计 got=%v", f.sent)
	}
}
