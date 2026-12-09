// pnl_open_inventory_test.go —— 工单O-87089 回归夹具：持仓期现货腿
// 「开仓资产转换≠即时亏损」根修面（fin_0381 open_inventory 桶+
// 仓平腿 occurred_at=closed_at 归窗）。
// 四案：持仓中买腿→桶显名 open_inventory 且不入 fin_pnl_net；
// 全平仓买卖腿差→按 closed_at 归窗计实现差（occurred_at 在窗外仍入）；
// 部分平仓（买-卖差额）→同口径；残尘（bare_bag 挂账）→腿差照常归窗
// （袋冲回=Go realizedSQL 第四并集腿同口径，视图面不重复计）。
package main

import (
	"context"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestPnlOpenInventoryCaliber(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal("fin migrate:", err)
	}
	// 共享 schema 径 Pool(t) 已定向清表（SeedRestore 序子→父）——
	// 夹具自足不清表（DELETE 父表会撞 FK）。

	mkexec := func() int64 {
		var eid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution
			(inst_id,notional_usd,state) VALUES('SATS-USDT',50,'legged')
			RETURNING id`).Scan(&eid); err != nil {
			t.Fatal("execution 桩:", err)
		}
		return eid
	}
	mkpos := func(eid int64, closed *time.Time, bag float64) int64 {
		var pid int64
		err := pool.QueryRow(ctx, `INSERT INTO fin_position
			(execution_id,inst_id,notional_usd,closed_at,
			 bare_bag_ccy,bare_bag_qty,bare_bag_usd)
			VALUES($1,'SATS-USDT',50,$2,
			 CASE WHEN $3>0 THEN 'SATS' END,
			 CASE WHEN $3>0 THEN 1 END,$3)
			RETURNING id`, eid, closed, bag).Scan(&pid)
		if err != nil {
			t.Fatal("position 桩:", err)
		}
		return pid
	}
	leg := func(kind string, amount float64, pos int64, at time.Time) {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
			(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at)
			VALUES($1,'okx','USDT',$2,$3,$4,'test',$5)`,
			kind, amount, pos, 9100+pos, at); err != nil {
			t.Fatal("腿桩:", err)
		}
	}

	now := time.Now()
	old := now.Add(-72 * time.Hour) // 腿发生时点——刻意窗外
	recent := now.Add(-time.Hour)   // 仓平时点——窗内

	// 案1 持仓中（#316/#317 病灶形）：买腿 -50，仓未平
	pOpen := mkpos(mkexec(), nil, 0)
	leg("spot_buy", -50, pOpen, old)

	// 案2 全平仓：买 -100(72h前) + 卖 +105(72h前)，仓 1h 前平
	pFull := mkpos(mkexec(), &recent, 0)
	leg("spot_buy", -100, pFull, old)
	leg("spot_sell", 105, pFull, old)

	// 案3 部分平仓：买 -100 + 卖 +60（残值走袋），仓 1h 前平
	pPart := mkpos(mkexec(), &recent, 19)
	leg("spot_buy", -100, pPart, old)
	leg("spot_sell", 60, pPart, old)

	// 案4 残尘：买 -50 + 卖 +30，bare_bag_usd=19，仓 1h 前平
	pDust := mkpos(mkexec(), &recent, 19)
	leg("spot_buy", -50, pDust, old)
	leg("spot_sell", 30, pDust, old)

	// ── 断言1：fin_pnl_net 24h 窗——持仓腿零计，平仓腿差按 closed_at 归窗
	var net float64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_pnl_net
		WHERE occurred_at>now()-interval '24 hours'`).Scan(&net); err != nil {
		t.Fatal("net 求和:", err)
	}
	// 案2 +5 + 案3 -40 + 案4 -20 = -55；案1 持仓腿不入
	if net != -55 {
		t.Fatalf("fin_pnl_net 24h=%v want -55（持仓腿入窗或平仓腿差未归窗）", net)
	}

	// ── 断言2：fin_pnl_bucket 桶显名——持仓腿=open_inventory，平仓腿=strategy
	var openN, stratN int
	if err := pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE bucket='open_inventory'),
		count(*) FILTER (WHERE bucket='strategy')
		FROM fin_pnl_bucket WHERE kind IN ('spot_buy','spot_sell')`).Scan(&openN, &stratN); err != nil {
		t.Fatal("bucket 分桶:", err)
	}
	if openN != 1 || stratN != 6 {
		t.Fatalf("桶分布 open_inventory=%d strategy=%d want 1/6", openN, stratN)
	}

	// ── 断言3：平仓腿 occurred_at 已重写=closed_at（窗外腿时点不再漂）
	var legTs time.Time
	if err := pool.QueryRow(ctx, `SELECT occurred_at FROM fin_pnl_net
		WHERE position_ref=$1 AND kind='spot_buy'`, pFull).Scan(&legTs); err != nil {
		t.Fatal("归窗时点读:", err)
	}
	if legTs.Sub(recent).Abs() > time.Minute {
		t.Fatalf("平仓腿 occurred_at=%v want≈closed_at %v", legTs, recent)
	}

	// ── 断言4：open_inventory 腿在 fin_pnl_bucket 仍可见（对账不缺腿）
	var openAmt float64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_pnl_bucket
		WHERE bucket='open_inventory'`).Scan(&openAmt); err != nil {
		t.Fatal("open_inventory 求和:", err)
	}
	if openAmt != -50 {
		t.Fatalf("open_inventory Σ=%v want -50（对账面腿丢失）", openAmt)
	}
}
