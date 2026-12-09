package guard

// contract_qty_test.go —— O-70980 合约量纲锚毕业件（audit/1208-fengkong
// dc5dcc3fc 两 RED 锚转正+ctVal 缺让位补案）。断言正确语义常驻跑：
//
//	①dirFloating：sz_unit='contract' 腿 qty_base NULL 时按 sz×ctVal 折
//	  base 盯市（产线合约腿 qty_base NULL=结构性浮亏失明根修）；
//	  ctVal 缺=该 inst 整体让位+dir_leg_px_missing 计数，不虚零不放大。
//	②bareBags/noteSettledLeg：合约类乐器（SWAP∪datedFUT）残袋对拍走
//	  ContractPos 残仓径——与 sizing.go/emergency.go IsContractInst
//	  单源对齐，datedFUT 不再误派 SpotAvailBal 把张数当 base 币量。

import (
	"context"
	"math"
	"testing"
	"time"
)

// attachInstrCtVal 测试面值注入（instrCtVal 全局假件表——AttachCtVal 覆盖
// setup 默认挂载，defer 复原防跨测渗漏）。
func attachInstrCtVal(t *testing.T, w *Warden, inst string, ct float64) {
	t.Helper()
	old, had := instrCtVal[inst]
	instrCtVal[inst] = ct
	t.Cleanup(func() {
		if had {
			instrCtVal[inst] = old
		} else {
			delete(instrCtVal, inst)
		}
	})
	w.AttachCtVal(func(ctx context.Context, venue, instID string) (float64, bool) {
		if v, ok := instrCtVal[instID]; ok {
			return v, true
		}
		return 0, false
	})
}

// TestDirFloatingContractQtyUsesCtVal 合约腿浮亏量纲锚：10 张×ctVal0.01
// =0.1 ETH，入场 100→mark80，浮亏=0.1×(80−100)=−2。qty_base NULL 不得
// 令 floating 恒零，sz 张数也不得缺 ctVal 因子。
func TestDirFloatingContractQtyUsesCtVal(t *testing.T) {
	ctx, w, _ := setup(t)
	dirClean(t, ctx, w)
	attachInstrCtVal(t, w, "ETH-USDT-SWAP", 0.01)
	var stratID, execID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		 VALUES('ETH-USDT-SWAP','dir-test','live',100,'okx','long_perp') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'ETH-USDT-SWAP',100,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
		 VALUES($1,1,'cl-o70980-dirfloat','okx','buy','ETH-USDT-SWAP',10,100,'filled','contract',NULL)`, execID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		 VALUES($1,$2,'ETH-USDT-SWAP',100,$3)`, execID, stratID, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx','ETH-USDT-SWAP',80)
		 ON CONFLICT (venue,inst_id) DO UPDATE SET last=80,ts=now()`); err != nil {
		t.Fatal(err)
	}
	got, err := w.dirFloating(ctx, "dir-test")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got-(-2)) > 1e-9 {
		t.Fatalf("方向族合约腿浮亏量纲错/失明: got=%v want=-2（sz10张×ctVal0.01=0.1ETH, entry100→mark80）；qty_base NULL 不得令 floating 恒零", got)
	}
}

// TestDirFloatingContractCtValMissingYields ctVal 缺=fail-closed 让位：
// 合约腿 ctVal 不可读→该 inst 浮亏整体跳过+dir_leg_px_missing 计数，
// 不得把张数当 base 虚构浮亏。
func TestDirFloatingContractCtValMissingYields(t *testing.T) {
	ctx, w, _ := setup(t)
	dirClean(t, ctx, w)
	delete(instrCtVal, "ETH-USDT-SWAP") // 面值缺席——ctValOf=false
	var stratID, execID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		 VALUES('ETH-USDT-SWAP','dir-test','live',100,'okx','long_perp') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'ETH-USDT-SWAP',100,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
		 VALUES($1,1,'cl-o70980-noval','okx','buy','ETH-USDT-SWAP',10,100,'filled','contract',NULL)`, execID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		 VALUES($1,$2,'ETH-USDT-SWAP',100,$3)`, execID, stratID, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx','ETH-USDT-SWAP',80)
		 ON CONFLICT (venue,inst_id) DO UPDATE SET last=80,ts=now()`); err != nil {
		t.Fatal(err)
	}
	before := w.rej.Snapshot()["guard/dir_leg_px_missing"]
	got, err := w.dirFloating(ctx, "dir-test")
	if err != nil {
		t.Fatal(err)
	}
	if got != 0 {
		t.Fatalf("ctVal 缺席 floating 应让位=0 got=%v——张数不得当 base 虚构", got)
	}
	if w.rej.Snapshot()["guard/dir_leg_px_missing"] <= before {
		t.Fatal("ctVal 缺让位未计 dir_leg_px_missing——让位须留痕")
	}
}

// TestDatedFutBareBagContractRoute datedFUT 残袋对拍路由锚：残袋/残仓
// 判定与 sizedCloseLegs/emergency 同口径——合约类乐器（SWAP∪datedFUT）
// 必须走 ContractPos 残仓径；datedFUT 漏进 bareBagSpot=把「张数」当
// base 币量估值/挂账，且读现货币余错 venue 面。
func TestDatedFutBareBagContractRoute(t *testing.T) {
	ctx, w, _ := setup(t)
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('guard.bare_bag_min_usd',to_jsonb('1'::text))
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	if err := w.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	rs := &recSizer{}
	w.AttachVenueSizer("okx", rs)
	var closeExec int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(inst_id,notional_usd,state) VALUES('BTC-USD-270326',100,'open') RETURNING id`).Scan(&closeExec); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
		 VALUES($1,1,'cl-o70980-bag','okx','buy','BTC-USD-270326',1,'filled','contract',1)`, closeExec); err != nil {
		t.Fatal(err)
	}
	cls := [2]CloseLeg{{Venue: "okx", InstID: "BTC-USD-270326", Side: "buy", Sz: 1, SzKnown: true}, {}}
	w.bareBags(ctx, posRow{id: 1}, legSet{}, cls, closeExec)
	for _, inst := range rs.spotCalls {
		if inst == "BTC-USD-270326" {
			t.Fatalf("datedFUT 残袋对拍误派 SpotAvailBal——合约类乐器须 ContractPos 残仓径")
		}
	}
	var routed bool
	for _, inst := range rs.contractCalls {
		if inst == "BTC-USD-270326" {
			routed = true
		}
	}
	if !routed {
		t.Fatalf("datedFUT 残袋对拍未经 ContractPos(spotCalls=%v)", rs.spotCalls)
	}
}
