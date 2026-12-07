package guard

// 演习仓隔离对抗锚（生产实证：simdrill 仓行混入全表扫被幻影触发真平，
// venue 净额模式下轧平活仓——根修=双向隔离：生产域滤演习仓行,
// 演习哨戒收窄只照护己 strategy 仓）。

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// mkPositionTpl mkPosition 模板变体——template_ref 可指定（演习仓
// fixture=simdrill_*），返 position id + strategy id。
func mkPositionTpl(t *testing.T, ctx context.Context, w *Warden, tpl, stratState string,
	perpSz float64, openedAt time.Time) (int64, int64) {
	t.Helper()
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES('BTC-USDT-SWAP',$1,$2,100,'okx') RETURNING id`,
		tpl, stratState).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'BTC-USDT-SWAP',100,'open') RETURNING id`,
		stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	for i, lg := range []struct {
		inst, side, unit string
		sz, qty          float64
	}{
		{"BTC-USDT", "buy", "base", 1, 1}, {"BTC-USDT-SWAP", "sell", "contract", perpSz, 0}} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled',$7,NULLIF($8,0))`,
			execID, i+1, fmt.Sprintf("cl-%d-%s", execID, lg.inst), lg.side, lg.inst, lg.sz, lg.unit, lg.qty); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		VALUES($1,$2,'BTC-USDT-SWAP',100,$3) RETURNING id`, execID, stratID, openedAt).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	return posID, stratID
}

// 锚①：生产域 warden 不见演习仓——同款 max_hold 触发件下 simdrill
// 仓行零照护（零平仓执行、零 guard_close 行、仓态原样）。
func TestDrillPosExcludedFromProd(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID, _ := mkPositionTpl(t, ctx, w, "simdrill_dir", "live", 1, time.Now().Add(-100*time.Hour))
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("演习仓不应触发平仓执行，got %d calls", len(fx.calls))
	}
	var state string
	var gcnt int
	if err := w.pool.QueryRow(ctx,
		`SELECT p.state, (SELECT count(*) FROM fin_guard_close g WHERE g.position_id=p.id)
		 FROM fin_position p WHERE p.id=$1`, posID).Scan(&state, &gcnt); err != nil {
		t.Fatal(err)
	}
	if state != "open" || gcnt != 0 {
		t.Fatalf("演习仓应原样 open 且无 guard_close 行，got state=%q gcnt=%d", state, gcnt)
	}
}

// 锚②：scoped warden 只照护己 strategy——己仓照平（max_hold），
// 他 strategy 生产仓零触（双向隔离另一向）。
func TestDrillScopedWardenOnlyOwn(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	drillPos, drillStrat := mkPositionTpl(t, ctx, w, "simdrill_dir", "live", 1, time.Now().Add(-100*time.Hour))
	prodPos, _ := mkPositionTpl(t, ctx, w, "guard-test", "live", 1, time.Now())
	w.OnlyStrategy(drillStrat)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("scoped warden 应只平己仓一次，got %d calls", len(fx.calls))
	}
	closed, state, _ := posClosed(t, ctx, w, drillPos)
	if !closed || state != "closed" {
		t.Fatalf("演习仓应被己 warden 平，got closed=%v state=%q", closed, state)
	}
	closed, state, _ = posClosed(t, ctx, w, prodPos)
	if closed || state == "closed" {
		t.Fatalf("生产仓不应被 scoped warden 触，got closed=%v state=%q", closed, state)
	}
}

// 锚③：loopProbe 三段同域收窄（审计驳回件实证——滞留扫漏滤则 scoped
// 演习 warden 对生产策略 suspendOpen=开仓权跨域熔断,与误杀同杀类）:
// 生产滞留 closing 行不挂起,己域滞留行照挂;FSM孤儿/reconcile同滤。
func TestDrillScopedLoopProbe(t *testing.T) {
	ctx, w, _ := setup(t)
	attachFakeAlerter(w)
	drillPos, drillStrat := mkPositionTpl(t, ctx, w, "simdrill_dir", "live", 1, time.Now())
	prodPos, prodStrat := mkPositionTpl(t, ctx, w, "guard-test", "live", 1, time.Now())
	for _, pid := range []int64{drillPos, prodPos} {
		if _, err := w.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,attempts,last_try_at,last_attempt_at,updated_at)
			VALUES($1,'closing','delta_drift',4,now(),now(),now())`, pid); err != nil {
			t.Fatal(err)
		}
	}
	w.OnlyStrategy(drillStrat)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_guard_suspend
		WHERE strategy_ref=$1 AND lifted_at IS NULL`, prodStrat).Scan(&n); err != nil || n != 0 {
		t.Fatalf("生产策略不应被 scoped warden 挂起 n=%d err=%v", n, err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_guard_suspend
		WHERE strategy_ref=$1 AND lifted_at IS NULL`, drillStrat).Scan(&n); err != nil || n != 1 {
		t.Fatalf("己域滞留策略应挂起 n=%d err=%v", n, err)
	}
}
