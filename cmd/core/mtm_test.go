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
	ctv := func(ctx context.Context, venue, inst string) (float64, bool) {
		if inst == "ETH-USDT-SWAP" {
			return 0.1, true
		}
		return 0, false
	}
	mv, err := mtmReader(pool, ctv)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// O-34287 验收③：非 SWAP 腿偏移=基币原量入基币键（币量不折 USDT、
	// 不需现价——量纲=币量非估值）；SWAP 增量仍 USDT 域。
	// ETH 买腿 +0.01 ETH；BTC 腿 +0.001 BTC（原币量径无价依赖）；
	// 合约腿 USDT −1；quote 额腿缺 base 量仍跳过。
	if d := mv[[2]string{"okx", "ETH"}]; d != 0.01 {
		t.Fatalf("ETH 基币偏移=%v 应 0.01（qty_base 原币量）", d)
	}
	if d := mv[[2]string{"okx", "BTC"}]; d != 0.001 {
		t.Fatalf("BTC 基币偏移=%v 应 0.001", d)
	}
	if d := mv[[2]string{"okx", "USDT"}]; d < -1.001 || d > -0.999 {
		t.Fatalf("USDT 域应仅合约增量 -1（现货全值已归基币键）: %v", d)
	}
	// closed 仓不入偏移。
	if _, err := pool.Exec(ctx, `UPDATE fin_position SET closed_at=now() WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	if mv, err = mtmReader(pool, ctv)(ctx); err != nil {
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
			VALUES($1,1,'open') RETURNING id`, "ETH-USDT-SWAP-"+tag).Scan(&xid); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,strategy_ref)
			VALUES($1,'ETH-USDT-SWAP',1,$2) RETURNING id`, xid, sid).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit)
			VALUES($1,1,$2,'okx','buy','ETH-USDT-SWAP',1,9999,'filled','contract')`,
			xid, "cl-"+tag); err != nil {
			t.Fatal(err)
		}
	}
	mkPos(drillSid, "drill")
	mkPos(liveSid, "live")
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),'okx','ETH-USDT-SWAP',2100)`); err != nil {
		t.Fatal(err)
	}
	ctv := func(ctx context.Context, venue, inst string) (float64, bool) { return 0.1, true }
	mv, err := mtmReader(pool, ctv)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 仅 live 仓腿入偏移：1×0.1×(2100−9999)=−789.9；drill 腿 px=9999 同
	// 构若泄漏会再叠 −789.9=−1579.8——断言恰为单份即排除实证。
	if d := mv[[2]string{"okx", "USDT"}]; d < -790 || d > -789 {
		t.Fatalf("USDT 偏移=%v 应仅 live 腿 −789.9（drill 腿已排）", d)
	}
}

// 工单#53748 验收锚：手动仓 upl 快照 60s 陈+鲜价跳 $8 夹具——对账消费点
// 须鲜 mark 重算（+8），不得用快照直给（−44.3415）；鲜度界/读败/entry 缺
// 三回退径各钉。
func TestMTMReaderManualPosFreshRecompute(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_account(account_id,venue,ccy,sub_type,state)
		VALUES('acc-mtm53748','okx','USDT','trading','active')`); err != nil {
		t.Fatal(err)
	}
	// 仓一行：快照 mtm_off=−44.3415（60s 陈旧值），entry=50000，cs=0.01，buy 1 手
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_position(account_id,venue,ticket,symbol,side,lots,contract_size,open_px,ccy,state,mtm_off,last_seen)
		VALUES('acc-mtm53748','okx','t1','BTC-USDT-SWAP','buy',1,0.01,50000,'USDT','open',-44.3415,now()-interval '60 seconds')`); err != nil {
		t.Fatal(err)
	}
	ctv := func(ctx context.Context, venue, inst string) (float64, bool) { return 0, false }

	// 案①鲜价跳 +800（mid=50800）→重算 upl=1×0.01×800=+8 非快照 −44.3415
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,bid,ask,last)
		VALUES(now(),'okx','BTC-USDT-SWAP',50799,50801,50800)`); err != nil {
		t.Fatal(err)
	}
	mv, err := mtmReader(pool, ctv)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d := mv[[2]string{"okx", "USDT"}]; d < 7.99 || d > 8.01 {
		t.Fatalf("鲜价重算 upl 应 +8 非快照 −44.3415（快照错位噪声）: %v", d)
	}

	// 案②tick 陈化（10min 前=破 5min 鲜度界）→回退快照 −44.3415
	if _, err := pool.Exec(ctx, `DELETE FROM md_ticks WHERE inst_id='BTC-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,bid,ask,last)
		VALUES(now()-interval '10 minutes','okx','BTC-USDT-SWAP',50799,50801,50800)`); err != nil {
		t.Fatal(err)
	}
	mv, err = mtmReader(pool, ctv)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d := mv[[2]string{"okx", "USDT"}]; d < -44.35 || d > -44.33 {
		t.Fatalf("陈 tick 破鲜度界应回退快照 −44.3415: %v", d)
	}

	// 案③tick 全缺→同回退快照（读败 fail-closed 保 visibility）
	if _, err := pool.Exec(ctx, `DELETE FROM md_ticks WHERE inst_id='BTC-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	mv, err = mtmReader(pool, ctv)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d := mv[[2]string{"okx", "USDT"}]; d < -44.35 || d > -44.33 {
		t.Fatalf("价缺应回退快照 −44.3415: %v", d)
	}

	// 案④open_px NULL∧mtm_off 在→快照回退径可达（NULL 扫败整行弃坑钉）
	if _, err := pool.Exec(ctx, `UPDATE fin_venue_position SET open_px=NULL WHERE ticket='t1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,bid,ask,last)
		VALUES(now(),'okx','BTC-USDT-SWAP',50799,50801,50800)`); err != nil {
		t.Fatal(err)
	}
	mv, err = mtmReader(pool, ctv)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if d := mv[[2]string{"okx", "USDT"}]; d < -44.35 || d > -44.33 {
		t.Fatalf("entry 缺应回退快照 −44.3415（鲜价在亦不可算价差）: %v", d)
	}
}
