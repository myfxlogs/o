package qtywatch

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
)

// 持仓面对账臂测试族（O-100010④）——venuePosQty signed 合约量折叠/
// ledgerPosQty 三源合计+simdrill 剔除/posEsc 差阈升件。
// 测试 inst 前缀 TSTQW- 与产线零撞；defer 清场防共享库污染。

func cleanupPos(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, q := range []string{
		`DELETE FROM fin_order_leg WHERE cl_ord_id LIKE 't-qwpos-%'`,
		`DELETE FROM fin_execution WHERE inst_id LIKE 'TSTQW-%'`,
		`DELETE FROM fin_external_position WHERE inst_id LIKE 'TSTQW-%'`,
		`DELETE FROM fin_venue_position WHERE symbol LIKE 'TSTQW-%'`,
		`DELETE FROM fin_strategy WHERE template_ref LIKE '%qwpos%'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
}

// TestVenuePosQtyFold venue 持仓面折叠：net 按 pos 符号/hedge 按
// posSide 归一、零仓行跳、同 inst 多行合并净额、meta 留痕。
func TestVenuePosQtyFold(t *testing.T) {
	r := &Runner{get: fakeGetter{
		"/api/v5/account/positions": json.RawMessage(`[
			{"instId":"TSTQW-A-USDT-SWAP","instType":"SWAP","pos":"-399","posSide":"net","notionalUsd":"24.79"},
			{"instId":"TSTQW-A-USDT-SWAP","instType":"SWAP","pos":"1","posSide":"long","notionalUsd":"0.06"},
			{"instId":"TSTQW-B-USDT-SWAP","instType":"SWAP","pos":"5.98","posSide":"short","notionalUsd":"6.1"},
			{"instId":"TSTQW-C-USDT-SWAP","instType":"SWAP","pos":"10","posSide":"long"},
			{"instId":"TSTQW-D-USDT-SWAP","instType":"SWAP","pos":"0","posSide":"net"},
			{"instId":"TSTQW-E-USDT-SWAP","instType":"SWAP","pos":"-2.5","posSide":""}
		]`),
	}}
	v, meta, err := r.venuePosQty(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// A=net -399 + hedge long +1 = -398（同 inst 合并净额）。
	if math.Abs(v["TSTQW-A-USDT-SWAP"]+398) > 1e-9 {
		t.Fatalf("A 合并净额=%v 应=-398", v["TSTQW-A-USDT-SWAP"])
	}
	if math.Abs(v["TSTQW-B-USDT-SWAP"]+5.98) > 1e-9 {
		t.Fatalf("B short=%v 应=-5.98", v["TSTQW-B-USDT-SWAP"])
	}
	if math.Abs(v["TSTQW-C-USDT-SWAP"]-10) > 1e-9 {
		t.Fatalf("C long=%v 应=+10", v["TSTQW-C-USDT-SWAP"])
	}
	if _, ok := v["TSTQW-D-USDT-SWAP"]; ok {
		t.Fatal("零仓行不应入图")
	}
	if math.Abs(v["TSTQW-E-USDT-SWAP"]+2.5) > 1e-9 {
		t.Fatalf("E posSide空 net符号=%v 应=-2.5", v["TSTQW-E-USDT-SWAP"])
	}
	if meta["TSTQW-A-USDT-SWAP"].instType != "SWAP" ||
		meta["TSTQW-A-USDT-SWAP"].notional != "24.79" {
		t.Fatalf("meta 留痕=%+v", meta["TSTQW-A-USDT-SWAP"])
	}
}

// TestLedgerPosQty 三源合计+剔除面：O open exec 腿 signed 合计/
// closed·failed·simdrill exec 不入/册外仓 open 入·closed 不入/
// fin_venue_position 同集镜像不取（双计防线）。
func TestLedgerPosQty(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	cleanupPos(t, ctx, pool)
	defer cleanupPos(t, ctx, pool)

	var stratReal, stratSim int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy
		(inst_id,template_ref,state,notional_usd)
		VALUES('TSTQW-A-USDT-SWAP','t-qwpos-real','paper',100) RETURNING id`).Scan(&stratReal); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy
		(inst_id,template_ref,state,notional_usd)
		VALUES('TSTQW-D-USDT-SWAP','simdrill:t-qwpos-sim','retired',50) RETURNING id`).Scan(&stratSim); err != nil {
		t.Fatal(err)
	}
	mkExec := func(strat int64, inst, state string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution
			(strategy_ref,inst_id,notional_usd,state)
			VALUES($1,$2,100,$3) RETURNING id`, strat, inst, state).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mkLeg := func(exec int64, no int, side, inst string, sz float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg
			(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled','contract')`,
			exec, no, "t-qwpos-"+inst, side, inst, sz); err != nil {
			t.Fatal(err)
		}
	}
	// e1 open real：A swap sell 399(→-399)+B swap buy 5(→+5)+A spot 腿（剔）。
	e1 := mkExec(stratReal, "TSTQW-A-USDT-SWAP", "open")
	mkLeg(e1, 1, "sell", "TSTQW-A-USDT-SWAP", 399)
	mkLeg(e1, 2, "buy", "TSTQW-B-USDT-SWAP", 5)
	if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg
		(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit)
		VALUES($1,3,'t-qwpos-spot','okx','buy','TSTQW-A-USDT',10,'filled','base')`, e1); err != nil {
		t.Fatal(err)
	}
	// e2 closed：C sell 10——closed exec 敞口已了不入。
	e2 := mkExec(stratReal, "TSTQW-C-USDT-SWAP", "closed")
	mkLeg(e2, 1, "sell", "TSTQW-C-USDT-SWAP", 10)
	// e3 open simdrill：D sell 7——演习腿 venue 标签 okx 实结算 sim 不入。
	e3 := mkExec(stratSim, "TSTQW-D-USDT-SWAP", "open")
	mkLeg(e3, 1, "sell", "TSTQW-D-USDT-SWAP", 7)
	// e4 failed：E buy 3——终态不入。
	e4 := mkExec(stratReal, "TSTQW-E-USDT-SWAP", "failed")
	mkLeg(e4, 1, "buy", "TSTQW-E-USDT-SWAP", 3)

	// 册外仓：F open short 5.98(→-5.98)；G closed 不入。
	for _, row := range []struct {
		key, inst, dir string
		pos            float64
		st             string
	}{
		{"t-qwpos-f", "TSTQW-F-USDT-SWAP", "short", 5.98, "open"},
		{"t-qwpos-g", "TSTQW-G-USDT-SWAP", "long", 8, "closed"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_external_position
			(account_id,venue,dedup_key,inst_id,inst_type,pos_side,dir,pos,state)
			VALUES('okx:trading','okx',$1,$2,'SWAP','net',$3,$4,$5)`,
			row.key, row.inst, row.dir, row.pos, row.st); err != nil {
			t.Fatal(err)
		}
	}
	// fin_venue_position 同集镜像——H open sell 3 不应入图（双计防线）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_position
		(account_id,venue,ticket,symbol,side,lots,state)
		VALUES('okx:trading','okx','t-qwpos-h','TSTQW-H-USDT-SWAP','sell',3,'open')`); err != nil {
		t.Fatal(err)
	}

	r := newTestRunner(t, ctx, pool)
	got, err := r.ledgerPosQty(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got["TSTQW-A-USDT-SWAP"]+399) > 1e-9 {
		t.Fatalf("A=%v 应=-399", got["TSTQW-A-USDT-SWAP"])
	}
	if math.Abs(got["TSTQW-B-USDT-SWAP"]-5) > 1e-9 {
		t.Fatalf("B=%v 应=+5", got["TSTQW-B-USDT-SWAP"])
	}
	if math.Abs(got["TSTQW-F-USDT-SWAP"]+5.98) > 1e-9 {
		t.Fatalf("F=%v 应=-5.98", got["TSTQW-F-USDT-SWAP"])
	}
	for _, absent := range []string{
		"TSTQW-C-USDT-SWAP", "TSTQW-D-USDT-SWAP", "TSTQW-E-USDT-SWAP",
		"TSTQW-G-USDT-SWAP", "TSTQW-H-USDT-SWAP", "TSTQW-A-USDT",
	} {
		if _, ok := got[absent]; ok {
			t.Fatalf("%s 不应入账本持仓图（值=%v）", absent, got[absent])
		}
	}
}

// TestPosEsc 差阈升件：venue↔ledger 持仓差>posEPS 升 ops_event
// （scope=qtywatch_pos_<inst>）；相等不报；单边在仓两向皆报。
func TestPosEsc(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	r := newTestRunner(t, ctx, pool)
	meta := map[string]posMeta{"TSTQW-Z-USDT-SWAP": {instType: "SWAP", notional: "1.5"}}
	// 相等→不报。
	r.posEsc(ctx,
		map[string]float64{"TSTQW-A-USDT-SWAP": -399},
		nil,
		map[string]float64{"TSTQW-A-USDT-SWAP": -399})
	if n := escCount(t, ctx, pool, "qtywatch_pos_TSTQW-A-USDT-SWAP"); n != 0 {
		t.Fatalf("相等误报 n=%d", n)
	}
	// 账本有声明 venue 无仓（CRML exec#1360 型残腿）→报。
	r.posEsc(ctx, map[string]float64{}, meta,
		map[string]float64{"TSTQW-Z-USDT-SWAP": -16})
	if n := escCount(t, ctx, pool, "qtywatch_pos_TSTQW-Z-USDT-SWAP"); n != 1 {
		t.Fatalf("账本单边漏报 n=%d", n)
	}
	// venue 有仓账本无声明（册外裸仓）→报。
	r.posEsc(ctx,
		map[string]float64{"TSTQW-Y-USDT-SWAP": 5.98},
		map[string]posMeta{"TSTQW-Y-USDT-SWAP": {instType: "SWAP"}},
		map[string]float64{})
	if n := escCount(t, ctx, pool, "qtywatch_pos_TSTQW-Y-USDT-SWAP"); n != 1 {
		t.Fatalf("venue 单边漏报 n=%d", n)
	}
	// 阈内微差不报（posEPS=1e-6——0.0000005 合约差跳过）。
	r.posEsc(ctx,
		map[string]float64{"TSTQW-W-USDT-SWAP": 10.0000005},
		nil,
		map[string]float64{"TSTQW-W-USDT-SWAP": 10})
	if n := escCount(t, ctx, pool, "qtywatch_pos_TSTQW-W-USDT-SWAP"); n != 0 {
		t.Fatalf("阈内误报 n=%d", n)
	}
}
