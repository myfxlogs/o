package main

import (
	"context"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// T-0087 锚①：开现货仓后偏移含现货全值（非仅增量），与合约腿增量并轨；
// 价缺腿按 0 加不减；closed 仓不入偏移。
func TestMTMReaderSpotFullValueAndSwapIncrement(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	var xid, pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('ETH-USDT',25,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd)
		VALUES($1,'ETH-USDT',25) RETURNING id`, xid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	legs := []struct {
		no         int
		side, inst string
		sz, px     float64
		szUnit     string
		qtyBase    float64
	}{
		{1, "buy", "ETH-USDT", 0.01, 2000, "base", 0.01},       // 现货腿：全值 +0.01×2100=+21（实填币量径）
		{2, "sell", "ETH-USDT-SWAP", 0.1, 2000, "contract", 0}, // 合约腿：增量 −0.1×0.1×(2100−2000)=−1
		{3, "buy", "BTC-USDT", 0.001, 50000, "base", 0.001},    // 价缺腿：无 tick 按 0 加不减
		{4, "buy", "BTC-USDT", 24.13, 0, "quote", 0},           // quote 额腿缺 base 量：跳过不产假偏移（T-0107）
	}
	for _, l := range legs {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,$7,'filled',$8,NULLIF($9,0))`,
			xid, l.no, "cl-t87", l.side, l.inst, l.sz, l.px, l.szUnit, l.qtyBase); err != nil {
			t.Fatal(err)
		}
	}
	for _, tk := range []struct {
		inst string
		last float64
	}{{"ETH-USDT", 2100}, {"ETH-USDT-SWAP", 2100}} {
		if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
			VALUES(now(),'okx',$1,$2)`, tk.inst, tk.last); err != nil {
			t.Fatal(err)
		}
	}
	mv, err := mtmReader(pool)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// O-34287 验收③：非 SWAP 腿偏移=基币原量入基币键（币量不折 USDT、
	// 不需现价——量纲=币量非估值）。
	// ETH 买腿 +0.01 ETH；BTC 腿 +0.001 BTC（原币量径无价依赖）；
	// 工单#58664：合约腿 upl 发射退役——USDT 键恒零（现金基对拍
	// 浮盈两侧同不入）；quote 额腿缺 base 量仍跳过。
	if d := mv[[2]string{"okx", "ETH"}]; d != 0.01 {
		t.Fatalf("ETH 基币偏移=%v 应 0.01（qty_base 原币量）", d)
	}
	if d := mv[[2]string{"okx", "BTC"}]; d != 0.001 {
		t.Fatalf("BTC 基币偏移=%v 应 0.001", d)
	}
	if d := mv[[2]string{"okx", "USDT"}]; d != 0 {
		t.Fatalf("USDT 域应恒零——合约 upl 退役（工单#58664 现金基对拍）: %v", d)
	}
	// closed 仓不入偏移。
	if _, err := pool.Exec(ctx, `UPDATE fin_position SET closed_at=now() WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	if mv, err = mtmReader(pool)(ctx); err != nil {
		t.Fatal(err)
	} else if len(mv) != 0 {
		t.Fatalf("closed 仓应零偏移: %v", mv)
	}
}

// O-46573 锚：simdrill 演习仓 filled 腿（真 venue 键+造数 px）不入 recon
// mtm 偏移集——esc#46545 幻影差根修；对照组非 simdrill 策略仓腿照计。
func TestMTMReaderExcludesSimdrillLegs(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	var drillSid, liveSid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		VALUES('drill-i','simdrill:cell:t','live',1,'okx') RETURNING id`).Scan(&drillSid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		VALUES('live-i','trend-x','live',1,'okx') RETURNING id`).Scan(&liveSid); err != nil {
		t.Fatal(err)
	}
	mkPos := func(sid int64, tag string) {
		var xid, pid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
			VALUES($1,1,'open') RETURNING id`, "ETH-USDT-"+tag).Scan(&xid); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,strategy_ref)
			VALUES($1,'ETH-USDT',1,$2) RETURNING id`, xid, sid).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
			VALUES($1,1,$2,'okx','buy','ETH-USDT',0.01,2000,'filled','base',0.01)`,
			xid, "cl-"+tag); err != nil {
			t.Fatal(err)
		}
	}
	mkPos(drillSid, "drill")
	mkPos(liveSid, "live")
	mv, err := mtmReader(pool)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 仅 live 仓腿入偏移：+0.01 ETH 基币量；drill 腿同构若泄漏会再叠
	// +0.01=0.02——断言恰为单份即排除实证（工单#58664 后改现货腿夹具
	// ——合约腿 upl 已退役零发射，simdrill 排除义须现货量镜像承托）。
	if d := mv[[2]string{"okx", "ETH"}]; d != 0.01 {
		t.Fatalf("ETH 偏移=%v 应仅 live 腿 +0.01（drill 腿已排）", d)
	}
}

// O-70640 锚：bill 原生币腿已入账的 O 自执行腿 mtm 让位防双计——
// spotNative 对每币 bill 无条件落 cashflow（O 单不判别），open 仓
// 镜像再叠 qty_base=幻影 2x（exec1739 OKB-USDT 实证）。覆盖判别=
// bill.raw clOrdId+基币 ccy 须有 fin_cashflow 实证行；bill 未落地/
// 仅 bill 行无 cashflow/仅计价币 cashflow=照计单账不错账。
func TestMTMReaderSkipsBillCoveredLegs(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	mkLeg := func(clOrdID string) {
		var xid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
			VALUES('ETH-USDT',25,'open') RETURNING id`).Scan(&xid); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd)
			VALUES($1,'ETH-USDT',25)`, xid); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
			VALUES($1,1,$2,'okx','buy','ETH-USDT',0.01,2000,'filled','base',0.01)`,
			xid, clOrdID); err != nil {
			t.Fatal(err)
		}
	}
	mkLeg("cl-covered")   // bill+cashflow 已落地 → mtm 让位
	mkLeg("cl-uncovered") // 无 bill → mtm 照计
	mkLeg("cl-billonly")  // bill 行在册无 cashflow → 照计（覆盖须 cashflow 实证）
	mkLeg("cl-quoteonly") // 仅计价币 cashflow → 不误标基币覆盖，照计
	var billCov, billOnly, billQuote int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_venue_bill(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,raw)
		VALUES('b-cov',now(),'ETH-USDT','SPOT','ETH','2','1',0.01,0,'{"clOrdId":"cl-covered"}') RETURNING id`).Scan(&billCov); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_venue_bill(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,raw)
		VALUES('b-only',now(),'ETH-USDT','SPOT','ETH','2','1',0.01,0,'{"clOrdId":"cl-billonly"}') RETURNING id`).Scan(&billOnly); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_venue_bill(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,raw)
		VALUES('b-quote',now(),'ETH-USDT','SPOT','USDT','2','2',-20,0,'{"clOrdId":"cl-quoteonly"}') RETURNING id`).Scan(&billQuote); err != nil {
		t.Fatal(err)
	}
	// cashflow 实证：covered 腿基币行 + quoteonly 腿计价币行；billonly 无 cashflow
	for _, cf := range []struct {
		ref  int64
		ccy  string
		kind string
		amt  float64
	}{{billCov, "ETH", "spot_buy", 0.01}, {billQuote, "USDT", "spot_sell", -20}} {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
			VALUES($4,'okx',$2,$3,$1,'fin_venue_bill',now())`, cf.ref, cf.ccy, cf.amt, cf.kind); err != nil {
			t.Fatal(err)
		}
	}
	mv, err := mtmReader(pool)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 仅 uncovered+billonly+quoteonly 三腿入偏移=+0.03；covered 腿让位。
	if d := mv[[2]string{"okx", "ETH"}]; d != 0.03 {
		t.Fatalf("ETH 偏移=%v 应 0.03（covered 腿已让位，三未覆盖腿照计）", d)
	}
}

// 工单#58664 退役钉：手动仓 fin_venue_position 在仓行 upl 发射全割——
// 现金基对拍下 upl 两侧同不入对账（#53748 鲜 mark 重算链被本票吸收
// 取代——upl 永不入对账=测量错位绝根）；fin_venue_position 行在册
// 亦零偏移，合约/手动两族 upl 键恒缺。
func TestMTMReaderUplRetired(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_account(account_id,venue,ccy,sub_type,state)
		VALUES('acc-mtm58664','okx','USDT','trading','active')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_position(account_id,venue,ticket,symbol,side,lots,contract_size,open_px,ccy,state,mtm_off,last_seen)
		VALUES('acc-mtm58664','okx','t1','BTC-USDT-SWAP','buy',1,0.01,50000,'USDT','open',-44.3415,now())`); err != nil {
		t.Fatal(err)
	}
	// 合约策略腿同栽——两族 upl 源齐在
	var xid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('BTC-USDT-SWAP',25,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd)
		VALUES($1,'BTC-USDT-SWAP',25)`, xid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit)
		VALUES($1,1,'cl-58664','okx','buy','BTC-USDT-SWAP',1,50000,'filled','contract')`, xid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,bid,ask,last)
		VALUES(now(),'okx','BTC-USDT-SWAP',50799,50801,50800)`); err != nil {
		t.Fatal(err)
	}
	mv, err := mtmReader(pool)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(mv) != 0 {
		t.Fatalf("两族 upl 源齐在亦应零偏移——现金基对拍浮盈两侧同不入（工单#58664）: %v", mv)
	}
}
