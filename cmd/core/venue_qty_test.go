package main

// venue_qty_test.go —— O-70660 币量本位 NAV 判据桩测（业主裁决 Q1=B
// 成本本位 proxy-dd + Q2 五分母稳定币量 + Q3 零成本贡献 0）：
//   - spotCostBasis：fin_order_leg 现货腿均价法回放（qty_base 权威/
//     sz_unit 消歧/衍生品与非稳定报价对结构性排除/未消歧腿禁猜跳腿）；
//   - qtyProxyOf：proxy 判据核纯算——换仓对冲不动/低卖真损捕获/
//     零成本币贡献 0/covered 封顶腿账外数量；
//   - stableQtyNAV：分母公共读面——ledger|report_daily 稳定币种和，
//     逐币最新帧+48h 鲜窗，venue='okx' 判据柱行不混入。

import (
	"context"
	"math"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
)

func qtyTestPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Pool(t)
	for _, q := range []string{
		`DELETE FROM fin_order_leg WHERE cl_ord_id LIKE 't-qty%'`,
		// 本测试 execution 清场=无腿孤儿径——他测带腿 execution 不误删。
		`DELETE FROM fin_execution e WHERE e.inst_id IN ('BTC-USDT','ETH-USDT','OKB-USDT')
		  AND NOT EXISTS (SELECT 1 FROM fin_order_leg l WHERE l.execution_id=e.id)`,
		`DELETE FROM md_equity_curve WHERE venue='ledger'`,
		`DELETE FROM fin_transit_hold WHERE note='t-qty-transit'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return pool, ctx
}

func qtyExec(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int64 {
	t.Helper()
	var xid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('BTC-USDT',100,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	return xid
}

func qtyLeg(t *testing.T, ctx context.Context, pool *pgxpool.Pool, xid int64, no int,
	side, inst string, sz, px float64, szUnit string, qtyBase *float64) {
	t.Helper()
	var pxArg, qbArg, suArg any
	if px > 0 {
		pxArg = px
	}
	if qtyBase != nil {
		qbArg = *qtyBase
	}
	if szUnit != "" {
		suArg = szUnit // 空=未消歧 NULL（sz_unit CHECK 仅 base/quote/contract）
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg
		(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
		VALUES($1,$2,$3,'okx',$4,$5,$6,$7,'filled',$8,$9)`,
		xid, no, "t-qty", side, inst, sz, pxArg, suArg, qbArg); err != nil {
		t.Fatal(err)
	}
}

func f64p(v float64) *float64 { return &v }

// TestSpotCostBasisReplay 均价法回放：qty_base 权威+卖出均价结转+
// 全退清零；sz_unit 消歧三分支（base/quote/未消歧 NULL 禁猜跳腿）；
// 衍生品腿（SWAP）/稳定币基座对/非稳定报价对/缺 px 腿结构性排除。
func TestSpotCostBasisReplay(t *testing.T) {
	pool, ctx := qtyTestPool(t)
	xid := qtyExec(t, ctx, pool)
	// BTC：两笔买入均价 65000 → 卖 0.4 均价结转 → covered=0.6 avg=65000。
	qtyLeg(t, ctx, pool, xid, 1, "buy", "BTC-USDT", 0.5, 60000, "base", f64p(0.5))
	qtyLeg(t, ctx, pool, xid, 2, "buy", "BTC-USDT", 0.5, 70000, "base", f64p(0.5))
	qtyLeg(t, ctx, pool, xid, 3, "sell", "BTC-USDT", 0.4, 80000, "base", f64p(0.4))
	// ETH：sz_unit=quote 腿 qty_base 缺席→sz÷px 推导（2000USDT÷2000=1.0）。
	qtyLeg(t, ctx, pool, xid, 4, "buy", "ETH-USDT", 2000, 2000, "quote", nil)
	// 排除面：SWAP 衍生品腿/稳定币基座对/非稳定报价对/未消歧腿/缺 px 腿。
	qtyLeg(t, ctx, pool, xid, 5, "buy", "BTC-USDT-SWAP", 0.1, 60000, "contract", nil)
	qtyLeg(t, ctx, pool, xid, 6, "buy", "USDT-USD", 100, 1, "base", f64p(100))
	qtyLeg(t, ctx, pool, xid, 7, "buy", "BTC-EUR", 0.1, 60000, "base", f64p(0.1))
	qtyLeg(t, ctx, pool, xid, 8, "buy", "OKB-USDT", 10, 100, "", nil)   // sz_unit NULL 未消歧=禁猜跳腿
	qtyLeg(t, ctx, pool, xid, 9, "buy", "OKB-USDT", 10, 0, "base", nil) // px 缺=成本不可计跳腿
	// state 非 filled 腿不入回放。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg
		(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
		VALUES($1,10,'t-qty-f','okx','buy','OKB-USDT',10,100,'failed','base',10)`, xid); err != nil {
		t.Fatal(err)
	}
	cost, err := spotCostBasis(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	btc, ok := cost["BTC"]
	if !ok || math.Abs(btc.covered-0.6) > 1e-9 || math.Abs(btc.avg-65000) > 1e-6 {
		t.Fatalf("BTC 成本=covered %.6f avg %.2f（应 0.6/65000）: %+v", btc.covered, btc.avg, cost)
	}
	eth, ok := cost["ETH"]
	if !ok || math.Abs(eth.covered-1.0) > 1e-9 || math.Abs(eth.avg-2000) > 1e-6 {
		t.Fatalf("ETH 成本=covered %.6f avg %.2f（应 1.0/2000——quote 腿 sz÷px 推导）: %+v", eth.covered, eth.avg, cost)
	}
	if _, bad := cost["OKB"]; bad {
		t.Fatalf("OKB 未消歧/缺 px 腿不应入成本表: %+v", cost["OKB"])
	}
	if len(cost) != 2 {
		t.Fatalf("成本表币种=%d（应恰 BTC/ETH——SWAP/稳定基座/非稳定报价对全排除）: %+v", len(cost), cost)
	}
}

// TestSpotCostBasisSellBelowCost 低卖真损路径：卖价低于均价→成本按均价
// 结转剩余持仓（均价不因卖价动——实现盈亏归稳定币实收侧）。
func TestSpotCostBasisSellBelowCost(t *testing.T) {
	pool, ctx := qtyTestPool(t)
	xid := qtyExec(t, ctx, pool)
	qtyLeg(t, ctx, pool, xid, 1, "buy", "BTC-USDT", 1, 50000, "base", f64p(1))
	qtyLeg(t, ctx, pool, xid, 2, "sell", "BTC-USDT", 0.5, 40000, "base", f64p(0.5)) // 低卖半仓
	cost, err := spotCostBasis(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	btc := cost["BTC"]
	if math.Abs(btc.covered-0.5) > 1e-9 || math.Abs(btc.avg-50000) > 1e-6 {
		t.Fatalf("低卖后成本=covered %.4f avg %.2f（应 0.5/50000——均价结转不随卖价动）: %+v", btc.covered, btc.avg, btc)
	}
}

// TestQtyProxyOf 判据核纯算四锚（业主裁 Q1=B/Q3）：
// ①换仓对冲不动——USDT→BTC 同额 proxy 守恒（无假回撤病灶反演）；
// ②低卖真损捕获——stable 实收<成本→proxy 降；
// ③零成本币贡献 0+covered 封顶腿账外数量；
// ④价噪结构性免疫——proxy 输入无价字段（BTC±5% 验收锚的判据面）。
func TestQtyProxyOf(t *testing.T) {
	cost := map[string]spotCost{"BTC": {avg: 50000, covered: 0.01}}
	// ① 换仓前 {USDT:900} proxy=900；换仓后 {USDT:400,BTC:0.01@50000}
	//    proxy=400+0.01×50000=900——分毫不动（摆渡/换仓假柱结构性归零）。
	if p := qtyProxyOf(map[string]float64{"USDT": 900}, nil); p != 900 {
		t.Fatalf("换仓前 proxy=%.2f 应 900", p)
	}
	if p := qtyProxyOf(map[string]float64{"USDT": 400, "BTC": 0.01}, cost); p != 900 {
		t.Fatalf("换仓后 proxy=%.2f 应 900（USDT−500 与 BTC_cost+500 对冲不动）", p)
	}
	// ② 低卖：BTC 0.01→0.004 实收 300 USDT（均价 50000 成本 500）——
	//    proxy=300+0.004×50000=500 <900=真损 400 捕获。
	if p := qtyProxyOf(map[string]float64{"USDT": 300, "BTC": 0.004}, cost); p != 500 {
		t.Fatalf("低卖 proxy=%.2f 应 500（真损经成本结转捕获）", p)
	}
	// ③ 零成本币（空投/未入账来源）贡献 0；venue 超腿账部分不计成本。
	p := qtyProxyOf(map[string]float64{"USDT": 400, "BTC": 0.02, "OKB": 100}, cost)
	if p != 900 { // BTC 只计 covered 0.01×50000=500，超出 0.01+OKB 全零成本
		t.Fatalf("零成本/超账 proxy=%.2f 应 900（腿账外数量不入判据）", p)
	}
	// ④ 全稳定币向量=裸加总（无成本依赖）。
	if p := qtyProxyOf(map[string]float64{"USDT": 300, "USDC": 200, "USD": 100}, nil); p != 600 {
		t.Fatalf("纯稳定 proxy=%.2f 应 600", p)
	}
}

// TestStableQtyNAV 分母公共读面：ledger|report_daily 稳定币种逐币
// 最新帧和（48h 鲜窗）；venue='okx' guard_dd_qty 判据柱行/非稳定币种/
// 陈帧结构性不混入；零行=0 让位。
func TestStableQtyNAV(t *testing.T) {
	pool, ctx := qtyTestPool(t)
	// 帧面：USDT 新旧帧竞逐币最新帧/BTC·ETH 非稳定币种不入/okx 判据柱行不混。
	if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve(ts,venue,ccy,equity,src) VALUES
		(now(),'ledger','USDT',100,'report_daily'),
		(now(),'ledger','USDC',50,'report_daily'),
		(now()-interval '1 hour','ledger','USD',25,'report_daily'),
		(now()-interval '3 days','ledger','USDT',999,'report_daily'),
		(now()-interval '3 days','ledger','BTC',0.5,'report_daily'),
		(now(),'okx','USDT',777,'guard_dd_qty'),
		(now(),'ledger','ETH',2,'report_daily')`); err != nil {
		t.Fatal(err)
	}
	got, err := stableQtyNAV(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got-175) > 1e-9 { // USDT 100（新帧胜旧 999）+USDC 50+USD 25
		t.Fatalf("stableQtyNAV=%.4f 应 175（逐币最新帧+稳定币种+venue 过滤+鲜窗）", got)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM md_equity_curve WHERE venue='ledger'`); err != nil {
		t.Fatal(err)
	}
	got, err = stableQtyNAV(ctx, pool)
	if err != nil || got != 0 {
		t.Fatalf("零行 stableQtyNAV=%.4f err=%v 应 0 让位", got, err)
	}
}

// TestFoldTransitHold 摆渡在途窗锚（O-71020 验收①——驳回③端到端
// 补件）：fin_transit_hold 未到期额按 ccy 维回加进向量——venue 侧
// 已扣+账侧挂账未核销期间同币种对称回加=proxy 序列连续；过期行/
// pool=nil 让位不虚构。
func TestFoldTransitHold(t *testing.T) {
	pool, ctx := qtyTestPool(t)
	// 摆渡窗实况：venue 读 {USDT:400,BTC:0.005}（BTC 在途 0.005 已扣），
	// 挂账未到期 USDT 100（另一笔）+BTC 0.005（本笔）→回加后
	// {USDT:500,BTC:0.01}——与摆渡前 {USDT:500,BTC:0.01} 全等=零假柱。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_transit_hold(ccy,amt,until,note) VALUES
		('USDT',100,now()+interval '60 seconds','t-qty-transit'),
		('BTC',0.005,now()+interval '60 seconds','t-qty-transit'),
		('ETH',9,now()-interval '1 hour','t-qty-transit')`); err != nil { // 过期行不回加
		t.Fatal(err)
	}
	qty := map[string]float64{"USDT": 400, "BTC": 0.005}
	if err := foldTransitHold(ctx, pool, qty); err != nil {
		t.Fatal(err)
	}
	if math.Abs(qty["USDT"]-500) > 1e-9 || math.Abs(qty["BTC"]-0.01) > 1e-9 {
		t.Fatalf("在途回加错: qty=%v 应 {USDT:500 BTC:0.01}（过期 ETH 行不得入）", qty)
	}
	if _, has := qty["ETH"]; has {
		t.Fatal("过期挂账行误回加——until>now() 窗语义破")
	}
	// proxy 连续性：回加后向量×成本表→proxy 与摆渡前全等。
	cost := map[string]spotCost{"BTC": {avg: 50000, covered: 0.02}}
	pre := qtyProxyOf(map[string]float64{"USDT": 500, "BTC": 0.01}, cost)
	post := qtyProxyOf(qty, cost)
	if math.Abs(pre-post) > 1e-9 {
		t.Fatalf("摆渡窗 proxy 假柱: pre=%.4f post=%.4f（应全等）", pre, post)
	}
	// pool=nil 让位——无账面宿主不虚构回加。
	qty2 := map[string]float64{"USDT": 1}
	if err := foldTransitHold(ctx, nil, qty2); err != nil || qty2["USDT"] != 1 {
		t.Fatalf("pool=nil 让位破: qty=%v err=%v", qty2, err)
	}
}
