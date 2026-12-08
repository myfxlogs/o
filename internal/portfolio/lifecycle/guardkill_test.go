package lifecycle

// guardkill_test.go —— O-70650 死亡循环闸锚：guard 杀仓冷却窗内禁重开
// （环境未证已变）；窗满+判词链全过=放行。

import (
	"context"
	"testing"
	"time"
)

// seedGuardKill 造策略名下最近一次 guard 杀仓事实：closed 仓+
// fin_guard_close.trigger_kind 非空（killedAgo 前杀）。
func seedGuardKill(t *testing.T, ctx context.Context, r *Runner, sid int64, killedAgo time.Duration) {
	t.Helper()
	var eid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'OP-USDT-SWAP',100,'closed') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state,opened_at,closed_at)
		VALUES($1,$2,'OP-USDT-SWAP',100,'closed',now()-interval '2 hours',now()-$3::interval)
		RETURNING id`, eid, sid, killedAgo.String()).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,attempts,updated_at)
		VALUES($1,'closed','delta_drift',1,now())`, pid); err != nil {
		t.Fatal(err)
	}
}

// 主锚：窗内（1h 前杀<8h 缺省）禁重开零调用；窗满（9h 前杀）放行。
func TestGuardKillCooldownBlocksReopen(t *testing.T) {
	ctx, r, fo := openerSetup(t)
	seedFlip(t, ctx, r)
	seedFunding(t, ctx, r)
	sid := mkStrategy(t, ctx, r, "live", time.Hour)
	seedAllCellsGreen(t, ctx, r)
	seedGuardKill(t, ctx, r, sid, time.Hour) // 1h 前 guard 杀——窗内
	r.openLive(ctx)
	if len(fo.calls) != 0 {
		t.Fatalf("guard 杀冷却窗内应禁重开: %+v", fo.calls)
	}
	// 窗满：杀仓推到 9h 前（>8h 缺省窗=一结算窗）——环境已变证据成立放行。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_position SET closed_at=now()-interval '9 hours'
		WHERE strategy_ref=$1`, sid); err != nil {
		t.Fatal(err)
	}
	r.openLive(ctx)
	if len(fo.calls) != 1 {
		t.Fatalf("冷却窗满应放行重开: %d 次", len(fo.calls))
	}
}

// 对照锚：无 guard 杀史=直通（fin_guard_close 无行/trigger 空=不拦）。
func TestGuardKillCooldownNoKillHistory(t *testing.T) {
	ctx, r, fo := openerSetup(t)
	seedFlip(t, ctx, r)
	seedFunding(t, ctx, r)
	sid := mkStrategy(t, ctx, r, "live", time.Hour)
	seedAllCellsGreen(t, ctx, r)
	// 自然平仓史（无 guard_close 行）——不算 guard 杀不拦。
	var eid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'OP-USDT-SWAP',100,'closed') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state,opened_at,closed_at)
		VALUES($1,$2,'OP-USDT-SWAP',100,'closed',now()-interval '2 hours',now()-interval '1 hour')`, eid, sid); err != nil {
		t.Fatal(err)
	}
	r.openLive(ctx)
	if len(fo.calls) != 1 {
		t.Fatalf("无 guard 杀史应直通开仓: %d 次", len(fo.calls))
	}
}

// 热键锚：lifecycle.guard_kill_cooldown_s 收窄窗——1h 前杀在 30min 窗外放行。
func TestGuardKillCooldownHotKey(t *testing.T) {
	ctx, r, fo := openerSetup(t)
	seedFlip(t, ctx, r)
	seedFunding(t, ctx, r)
	sid := mkStrategy(t, ctx, r, "live", time.Hour)
	seedAllCellsGreen(t, ctx, r)
	if _, err := r.pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES('lifecycle.guard_kill_cooldown_s','1800')
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	if err := r.cfg.Load(ctx); err != nil { // cfg 快照重载——热键生效（fasttrack_test 同径）
		t.Fatal(err)
	}
	seedGuardKill(t, ctx, r, sid, 45*time.Minute) // 45min 前杀>30min 窗=放行
	r.openLive(ctx)
	if len(fo.calls) != 1 {
		t.Fatalf("热键收窄窗后窗外应放行: %d 次", len(fo.calls))
	}
}
