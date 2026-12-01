package ledger

// settle_defer_test.go —— O-53410 平仓净产蒸发根修锚（spec 验收③）：
//   - 仓#190 形态复刻：平仓后 bill 腿迟落账→settle 延迟不冻（
//     settled_at 一次闸不吃未齐净额）；
//   - 迟腿静默过窗后结算=全腿合计（多腿同刻四腿全入）；
//   - 兜底时帽：closed_at 超 1h 腿仍飞亦结算（fail-visible 不永挂）。

import (
	"context"
	"testing"
)

// ageSettle 测试夹具回推——仅新平仓（closed_at 落近 2min）与其新簿
// 腿退过 grace 窗；老仓 closed_at/腿 ts 保持原值（归因窗语义不动）。
func ageSettle(t *testing.T, ctx context.Context, r *Runner) {
	t.Helper()
	if _, err := r.pool.Exec(ctx, `UPDATE fin_position
		SET closed_at=now()-interval '3 minutes'
		WHERE settled_at IS NULL AND state='closed'
		  AND closed_at>now()-interval '2 minutes'`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow
		SET ts=now()-interval '3 minutes'
		WHERE ts>now()-interval '2 minutes'`); err != nil {
		t.Fatal(err)
	}
}

func mkClosedPos(t *testing.T, ctx context.Context, r *Runner, inst string) int64 {
	t.Helper()
	var xid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES($1,50,'closed') RETURNING id`, inst).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,closed_at)
		VALUES($1,$2,50,now()) RETURNING id`, xid, inst).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

func settledOf(t *testing.T, ctx context.Context, r *Runner, pid int64) (float64, bool) {
	t.Helper()
	var amt float64
	var settled bool
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(settled_amount,0),
		settled_at IS NOT NULL FROM fin_position WHERE id=$1`,
		pid).Scan(&amt, &settled); err != nil {
		t.Fatal(err)
	}
	return amt, settled
}

// TestSettleDefersForLateLegs 仓#190 竞态复刻（spec 钦定失败测试先
// 行）：平仓同刻早期腿已簿（费+资金费），平仓腿迟 27s 落——settle
// 不得用未齐净额冻结 settled_at；迟腿静默过窗后结算=全腿合计。
func TestSettleDefersForLateLegs(t *testing.T) {
	ctx, r := setup(t)
	pid := mkClosedPos(t, ctx, r, "COAI-USDT-SWAP")
	// 持仓期已簿腿（平仓前账内）。
	for _, e := range []Entry{
		{Kind: "funding_settle", Venue: "okx", Ccy: "USDT", Amount: 0.0256, PositionRef: &pid, SourceRef: 1, SourceTable: "fin_order_leg"},
		{Kind: "fee", Venue: "okx", Ccy: "USDT", Amount: -0.5, PositionRef: &pid, SourceRef: 2, SourceTable: "fin_order_leg"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	// 平仓刚发生（closed_at 秒级新）+腿仍飞域——settle 必延迟：
	// 旧码此拍即冻 settled=−0.47（净产蒸发病灶锚）。
	if err := r.settle(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := settledOf(t, ctx, r, pid); ok {
		t.Fatal("平仓窗内 settle 应延迟不落 settled_at（仓#190 冻结病灶）")
	}
	// 迟腿落账——同 position_ref 同 ts 多腿（四腿 −2.91/−3.56/−0.51/−0.51）。
	for _, e := range []Entry{
		{Kind: "trade_pnl", Venue: "okx", Ccy: "USDT", Amount: -2.9095, PositionRef: &pid, SourceRef: 3, SourceTable: "fin_venue_bill"},
		{Kind: "trade_pnl", Venue: "okx", Ccy: "USDT", Amount: -3.56474, PositionRef: &pid, SourceRef: 4, SourceTable: "fin_venue_bill"},
		{Kind: "trade_pnl", Venue: "okx", Ccy: "USDT", Amount: -0.50505, PositionRef: &pid, SourceRef: 5, SourceTable: "fin_venue_bill"},
		{Kind: "trade_pnl", Venue: "okx", Ccy: "USDT", Amount: -0.51051, PositionRef: &pid, SourceRef: 6, SourceTable: "fin_venue_bill"},
		{Kind: "fee", Venue: "okx", Ccy: "USDT", Amount: -0.03, PositionRef: &pid, SourceRef: 7, SourceTable: "fin_venue_bill"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	// closed_at 回推过窗但腿 ts 仍新（腿刚簿=静默窗未过）→仍延迟。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_position
		SET closed_at=now()-interval '95 seconds' WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	if err := r.settle(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := settledOf(t, ctx, r, pid); ok {
		t.Fatal("仓腿 ts 静默窗未过——settle 应仍延迟")
	}
	// 腿静默过窗→结算=全腿合计（四腿全入不蒸发）。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow
		SET ts=now()-interval '95 seconds' WHERE position_ref=$1`, pid); err != nil {
		t.Fatal(err)
	}
	if err := r.settle(ctx); err != nil {
		t.Fatal(err)
	}
	amt, ok := settledOf(t, ctx, r, pid)
	if !ok {
		t.Fatal("静默达标应落 settled_at")
	}
	want := 0.0256 - 0.5 - 2.9095 - 3.56474 - 0.50505 - 0.51051 - 0.03
	if d := amt - want; d > 1e-6 || d < -1e-6 {
		t.Fatalf("settled=%.6f 应=%.6f（四腿合计全入）", amt, want)
	}
}

// TestSettleForceCap 兜底时帽：closed_at 超 1h 腿仍飞亦结算
// （fail-visible 不永挂——settled 反映当拍腿集）。
func TestSettleForceCap(t *testing.T) {
	ctx, r := setup(t)
	pid := mkClosedPos(t, ctx, r, "X-USDT-SWAP")
	if _, err := r.pool.Exec(ctx, `UPDATE fin_position
		SET closed_at=now()-interval '2 hours' WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := Post(ctx, r.pool, Entry{Kind: "trade_pnl", Venue: "okx",
		Ccy: "USDT", Amount: -1.5, PositionRef: &pid, SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	if err := r.settle(ctx); err != nil {
		t.Fatal(err)
	}
	amt, ok := settledOf(t, ctx, r, pid)
	if !ok || amt != -1.5 {
		t.Fatalf("超帽仓应强制结算 settled=%v ok=%v", amt, ok)
	}
	// 迟腿复算（settled_at 非终态化）：cap 强结后再落腿→净额重算。
	if _, err := Post(ctx, r.pool, Entry{Kind: "trade_pnl", Venue: "okx",
		Ccy: "USDT", Amount: -2.25, PositionRef: &pid, SourceRef: 2, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	if err := r.settle(ctx); err != nil {
		t.Fatal(err)
	}
	amt, ok = settledOf(t, ctx, r, pid)
	if !ok || amt != -3.75 {
		t.Fatalf("迟腿复算后 settled=%v 应 -3.75（-1.5-2.25）", amt)
	}
}
