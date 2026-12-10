package qtywatch

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/platform/writefail"
	"o/internal/store/pgstore"
)

// migrateBoth 跨域并集（md 链价表+fin 链账面/升件/快照——banrecheck
// 同例两链并集态 md 先 fin 后=历史重放方向）。
func migrateBoth(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
}

func newTestRunner(t *testing.T, ctx context.Context, pool *pgxpool.Pool) *Runner {
	t.Helper()
	return NewRunner(pool, config.New(pool)).AttachFin(pool)
}

// escCount 升件行计数（escpost.Insert 落 seat='探测席' event IN ('升件','候票','观测')
// esc_scope 列——断言面按 scope 精确键）。
func escCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, scope string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event IN ('升件','候票','观测') AND esc_scope=$1`,
		scope).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// fakeGetter 路径→载荷桩（缺席路径=err——venue 读败面桩测径）。
type fakeGetter map[string]json.RawMessage

func (f fakeGetter) Get(_ context.Context, path string) (json.RawMessage, error) {
	if v, ok := f[path]; ok {
		return v, nil
	}
	return nil, &fakeErr{path: path}
}

type fakeErr struct{ path string }

func (e *fakeErr) Error() string { return "fakeGetter 缺席: " + e.path }

// TestVenueQtyFold venue 五分量折叠：交易户 cashBal+stgyEq+funding
// bal+savings amt+dcd live 名义+transit 在途回加——{ccy:qty} 全币种。
func TestVenueQtyFold(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	defer func() {
		pool.Exec(ctx, `DELETE FROM fin_transit_hold WHERE ccy='USDT'`)
	}()
	if _, err := pool.Exec(ctx, `INSERT INTO fin_transit_hold(ccy,amt,until,note)
		VALUES('USDT',50,now()+interval '1 hour','t')`); err != nil {
		t.Fatal(err)
	}
	r := newTestRunner(t, ctx, pool)
	g := fakeGetter{
		"/api/v5/account/balance": json.RawMessage(
			`[{"details":[{"ccy":"BTC","cashBal":"0.5","stgyEq":"0.1"},` +
				`{"ccy":"USDT","cashBal":"1000","stgyEq":"0"}]}]`),
		"/api/v5/asset/balances": json.RawMessage(
			`[{"ccy":"USDT","bal":"500"},{"ccy":"DOGE","bal":"295.4"}]`),
		"/api/v5/finance/savings/balance": json.RawMessage(
			`[{"ccy":"USDT","amt":"200"}]`),
		"/api/v5/finance/sfp/dcd/order-history?limit=100": json.RawMessage(
			`[{"state":"live","notionalCcy":"USDT","notionalSz":"1400"},` +
				`{"state":"settled","settleCcy":"BTC","settleSz":"0.01"}]`),
	}
	r.AttachVenue(g)
	wl := map[[2]string]bool{} // 空集=settleCcy BTC 未注册→settleSz 入量
	qty, err := r.venueQty(ctx, wl)
	if err != nil {
		t.Fatal(err)
	}
	// BTC=0.5+0.1+0.01(settle 未注册)=0.61；USDT=1000+500+200+1400+50=3150；DOGE=295.4
	if qty["BTC"] < 0.609 || qty["BTC"] > 0.611 {
		t.Fatalf("BTC 折叠=%.6f 应≈0.61", qty["BTC"])
	}
	if qty["USDT"] < 3149 || qty["USDT"] > 3151 {
		t.Fatalf("USDT 折叠=%.2f 应≈3150", qty["USDT"])
	}
	if qty["DOGE"] < 295.39 || qty["DOGE"] > 295.41 {
		t.Fatalf("DOGE 折叠=%.4f 应≈295.4", qty["DOGE"])
	}
	// settleCcy 注册面：wlSet 含 okx:funding/BTC → settleSz 防双计剔除。
	wl2 := map[[2]string]bool{{"okx:funding", "BTC"}: true}
	qty2, err := r.venueQty(ctx, wl2)
	if err != nil {
		t.Fatal(err)
	}
	if qty2["BTC"] < 0.599 || qty2["BTC"] > 0.601 {
		t.Fatalf("BTC 注册面折叠=%.6f 应≈0.60（settleSz 剔除）", qty2["BTC"])
	}
}

// TestDiffEscBlindCoin 验收①：venue 有量账本零足迹币→升件（无价
// fail-closed 照报——XYZ 无价图=观测面盲区币恰是本臂存在理由）。
func TestDiffEscBlindCoin(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	r := newTestRunner(t, ctx, pool)
	p := params{diffUSD: 2, unpricedR: 0.10, moveUSD: 5, moveRel: 0.30, qtyEPS: 1e-9}
	r.diffEsc(ctx, map[string]float64{"XYZQW": 100}, map[string]float64{},
		nil, nil, map[string]float64{}, p)
	if n := escCount(t, ctx, pool, "qtywatch_diff_okx_XYZQW"); n != 1 {
		t.Fatalf("盲币升件数=%d 应=1", n)
	}
}

// TestDiffEscThresholdPriced 验收阈面：priced 差折 USD 对阈——
// 阈下不报/阈上报；qty 豁免先扣币量空间。
func TestDiffEscThresholdPriced(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	r := newTestRunner(t, ctx, pool)
	p := params{diffUSD: 2, unpricedR: 0.10, moveUSD: 5, moveRel: 0.30, qtyEPS: 1e-9}
	// BTC diff=0.0001×px50=$0.005 阈下→不报。
	r.diffEsc(ctx, map[string]float64{"BTC": 1.0001}, map[string]float64{"BTC": 1},
		nil, nil, map[string]float64{"BTC": 50}, p)
	if n := escCount(t, ctx, pool, "qtywatch_diff_okx_BTC"); n != 0 {
		t.Fatalf("阈下误报 n=%d", n)
	}
	// px=50000→$5 阈上→报。
	r.diffEsc(ctx, map[string]float64{"BTC": 1.0001}, map[string]float64{"BTC": 1},
		nil, nil, map[string]float64{"BTC": 50000}, p)
	if n := escCount(t, ctx, pool, "qtywatch_diff_okx_BTC"); n != 1 {
		t.Fatalf("阈上漏报 n=%d", n)
	}
	// qty 豁免全扣→rq≈0 不报（DOGQ 票币独立 scope 防 dedup 互压）。
	r.diffEsc(ctx, map[string]float64{"DOGQ": 500}, map[string]float64{},
		map[string]float64{"DOGQ": 500}, nil, map[string]float64{}, p)
	if n := escCount(t, ctx, pool, "qtywatch_diff_okx_DOGQ"); n != 0 {
		t.Fatalf("qty 豁免误报 n=%d", n)
	}
	// 静态 USD 豁免并入容差：diff_usd=0.0001×50000=$5，uex=10→不报。
	r.diffEsc(ctx, map[string]float64{"ETQ": 1.0001}, map[string]float64{"ETQ": 1},
		nil, map[string]float64{"ETQ": 10}, map[string]float64{"ETQ": 50000}, p)
	if n := escCount(t, ctx, pool, "qtywatch_diff_okx_ETQ"); n != 0 {
		t.Fatalf("usd 豁免误报 n=%d", n)
	}
}

// TestMoveEscZeroCost 验收②③：成本缺失币异动阈证——priced 折 USD
// 阈上报/阈下不报；无价相对阈；首拍无基线不报；稳定币结构性排除。
func TestMoveEscZeroCost(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	r := newTestRunner(t, ctx, pool)
	p := params{diffUSD: 2, unpricedR: 0.10, moveUSD: 5, moveRel: 0.30, qtyEPS: 1e-9}
	cost := map[string]spotCost{} // 空=全零成本（BTC venue 有量 covered=0）
	vqty := map[string]float64{"BTC": 0.001, "USDT": 9999}
	// 首拍无基线→不报（快照照写由 snapshot 件负责）。
	r.moveEsc(ctx, vqty, cost, map[string]float64{"BTC": 50000}, p, map[string]float64{})
	if n := escCount(t, ctx, pool, "qtywatch_costmiss_okx_BTC"); n != 0 {
		t.Fatalf("首拍误报 n=%d", n)
	}
	// prev=0.0005→Δ0.0005×50000=$25>阈$5→报。
	r.moveEsc(ctx, vqty, cost, map[string]float64{"BTC": 50000}, p,
		map[string]float64{"BTC": 0.0005})
	if n := escCount(t, ctx, pool, "qtywatch_costmiss_okx_BTC"); n != 1 {
		t.Fatalf("异动漏报 n=%d", n)
	}
	// dedup 24h 窗内同 scope 不重复落——换币种验阈下不报：
	// ETH prev=1.0 cur=1.001 Δ0.001×3000=$3<阈→不报（正常波动不误报）。
	vqty2 := map[string]float64{"ETH": 1.001, "BTC": 0.001, "USDT": 9999}
	r.moveEsc(ctx, vqty2, cost, map[string]float64{"ETH": 3000, "BTC": 50000}, p,
		map[string]float64{"ETH": 1.0, "BTC": 0.0005})
	if n := escCount(t, ctx, pool, "qtywatch_costmiss_okx_ETH"); n != 0 {
		t.Fatalf("阈下误报 n=%d", n)
	}
	// 无价币相对阈：NFT prev=100 cur=50 Δ=50%>30%→报。
	vqty3 := map[string]float64{"NFTQ": 50, "BTC": 0.001, "USDT": 9999}
	r.moveEsc(ctx, vqty3, cost, map[string]float64{"BTC": 50000}, p,
		map[string]float64{"NFTQ": 100, "BTC": 0.0005})
	if n := escCount(t, ctx, pool, "qtywatch_costmiss_okx_NFTQ"); n != 1 {
		t.Fatalf("无价相对阈漏报 n=%d", n)
	}
}

// TestCostMissSet 稳定币结构性排除+covered 封顶：venue≤covered 不入
// 集；venue>covered 差额=零成本量。
func TestCostMissSet(t *testing.T) {
	p := params{qtyEPS: 1e-9}
	vqty := map[string]float64{"BTC": 0.5, "ETH": 2.0, "USDT": 5000, "DOGE": 100}
	cost := map[string]spotCost{
		"BTC": {avg: 60000, covered: 0.4}, // 超出 0.1=零成本
		"ETH": {avg: 3000, covered: 2.0},  // 全覆盖→不入
	}
	cm := costMissSet(vqty, cost, p)
	if _, ok := cm["USDT"]; ok {
		t.Fatal("USDT 稳定币不应入零成本集")
	}
	if _, ok := cm["ETH"]; ok {
		t.Fatal("ETH 全覆盖不应入零成本集")
	}
	if cm["BTC"] < 0.099 || cm["BTC"] > 0.101 {
		t.Fatalf("BTC zero_cost=%.4f 应≈0.1", cm["BTC"])
	}
	if cm["DOGE"] < 99.9 {
		t.Fatalf("DOGE 无成本记录 zero_cost=%.2f 应≈100", cm["DOGE"])
	}
}

// TestSnapshotRoundtrip 量表快照往返：snapshot 落 ops_event→
// prevSnapshot 读回 venue 向量（moveEsc 基线源）。
func TestSnapshotRoundtrip(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	r := newTestRunner(t, ctx, pool)
	if prev := r.prevSnapshot(ctx); len(prev) != 0 {
		// 共享测试库可能有历史快照行——只验读径不炸+键形；
		// 本测写后读须见本拍值覆盖判据另验。
		_ = prev
	}
	vqty := map[string]float64{"BTC": 0.001, "USDT": 100}
	if err := r.snapshot(ctx, vqty); err != nil {
		t.Fatal(err)
	}
	got := r.prevSnapshot(ctx)
	if got["BTC"] < 0.0009 || got["BTC"] > 0.0011 || got["USDT"] < 99 {
		t.Fatalf("快照读回=%v 应见本拍 BTC≈0.001 USDT≈100", got)
	}
}

// TestCostReplayLedger 成本引擎 DB 径（venue_qty_test 同种子面
// 精简版——均价法回放 covered/avg 核验）。
func TestCostReplayLedger(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	// 孤儿腿清场（共享库防他测残留污染回放——venue_qty_test 同径）。
	for _, q := range []string{
		`DELETE FROM fin_order_leg WHERE cl_ord_id LIKE 't-qw-%'`,
		`DELETE FROM fin_execution WHERE inst_id='BTC-USDT' AND id NOT IN
		 (SELECT DISTINCT execution_id FROM fin_order_leg)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var xid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('BTC-USDT',100,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	leg := func(no int, side, inst string, sz, px float64, su string, qb *float64) {
		t.Helper()
		var pxA, qbA, suA any
		if px > 0 {
			pxA = px
		}
		if qb != nil {
			qbA = *qb
		}
		if su != "" {
			suA = su
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg
			(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,px,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,$7,'filled',$8,$9)`,
			xid, no, "t-qw-"+side, side, inst, sz, pxA, suA, qbA); err != nil {
			t.Fatal(err)
		}
	}
	f := func(v float64) *float64 { return &v }
	// BTC：买 0.5@60000+0.5@70000 均价 65000 → 卖 0.4 均价结转 → covered=0.6。
	leg(1, "buy", "BTC-USDT", 0.5, 60000, "base", f(0.5))
	leg(2, "buy", "BTC-USDT", 0.5, 70000, "base", f(0.5))
	leg(3, "sell", "BTC-USDT", 0.4, 80000, "base", f(0.4))
	r := newTestRunner(t, ctx, pool)
	cost, err := r.costReplay(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := cost["BTC"]
	if !ok {
		t.Fatal("BTC 成本条目缺席")
	}
	if c.covered < 0.59 || c.covered > 0.61 {
		t.Fatalf("BTC covered=%.4f 应≈0.6", c.covered)
	}
	if c.avg < 64900 || c.avg > 65100 {
		t.Fatalf("BTC avg=%.0f 应≈65000", c.avg)
	}
}

// wfPool writefail.Pool 桩——截获自报 Exec 实参（dedup=SQL 侧
// NOT EXISTS 24h，writefail_test.go 已钉语句形；本桩只证臂侧
// 调用面：seat/ticket/scope/detail 实参与不泄密判据）。
type wfPool struct {
	calls int
	args  []any
}

func (w *wfPool) Exec(_ context.Context, _ string, arguments ...any) (pgconn.CommandTag, error) {
	w.calls++
	w.args = arguments
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

// TestScanFailReportsEscalation O-99998 验收④⑥：拍败自报升件——
// heartbeat 只证进程活，扫描败必须落可去重升件行（writefail
// RESEARCH-TICK/qtywatch scope 24h 窗）；detail=err 原文且不载
// DSN/凭据形（://、password、PG_DSN 字样皆禁——观测面不外泄）。
func TestScanFailReportsEscalation(t *testing.T) {
	fp := &wfPool{}
	writefail.SetPool(fp)
	defer writefail.SetPool(nil)
	r := &Runner{}
	err := errors.New("ReconSets 读败: ERROR: permission denied for table fin_risk_decision (SQLSTATE 42501)")
	r.scanFail(context.Background(), err)
	if fp.calls != 1 {
		t.Fatalf("自报 Exec 次数=%d 应=1", fp.calls)
	}
	if fp.args[0] != "research/qtywatch" || fp.args[1] != "工单#O-99998" ||
		fp.args[3] != "RESEARCH-TICK/qtywatch" {
		t.Fatalf("自报实参 seat/ticket/scope=%v/%v/%v", fp.args[0], fp.args[1], fp.args[3])
	}
	note, _ := fp.args[2].(string)
	if !strings.Contains(note, "拍败: ReconSets 读败") {
		t.Fatalf("note 缺败因原文: %s", note)
	}
	for _, leak := range []string{"://", "password", "PG_DSN", "sslmode"} {
		if strings.Contains(note, leak) {
			t.Fatalf("note 泄密形 %q: %s", leak, note)
		}
	}
	// 连败两拍=两次调用（去重判据在库侧 NOT EXISTS——臂侧不吞报）。
	r.scanFail(context.Background(), err)
	if fp.calls != 2 {
		t.Fatalf("连败自报次数=%d 应=2（去重归 SQL 窗非臂侧）", fp.calls)
	}
}

// TestLedgerQtyFold 账本侧折叠：fin_cashflow venue='okx' 非 earn
// kinds 聚合+组件并入（ReconSets 空册=组件零——种子面只验现金流
// 聚合径；组件同源消费由 ReconSets 本体测试担保）。
func TestLedgerQtyFold(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	// 孤儿现金流清场（共享库——source_ref 随手造不撞 FK）。
	if _, err := pool.Exec(ctx,
		`DELETE FROM fin_cashflow WHERE source_table='qtywatch_test'`); err != nil {
		t.Fatal(err)
	}
	cf := func(ccy string, amt float64, kind string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
			(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id)
			VALUES($1,'okx',$2,$3,1,'qtywatch_test',now(),'okx:funding')`,
			kind, ccy, amt); err != nil {
			t.Fatal(err)
		}
	}
	cf("USDT", 1000, "deposit")
	cf("USDT", -50, "fee")
	cf("BTC", 0.5, "deposit")
	cf("DOGE", 295.4, "deposit")
	// earn_in/out 不入向量（同 recon 谓词）。
	cf("USDT", 999, "earn_in")
	r := newTestRunner(t, ctx, pool)
	// 组件直传空图（ReconSets 集成面由 ledger 包测试担保——本臂只验
	// 现金流聚合+豁免表读径）。
	lqty, qex, uex, err := r.ledgerQty(ctx, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if lqty["USDT"] < 949 || lqty["USDT"] > 951 {
		t.Fatalf("USDT 账本量=%.2f 应≈950（earn_in 999 不入）", lqty["USDT"])
	}
	if lqty["BTC"] < 0.49 || lqty["BTC"] > 0.51 {
		t.Fatalf("BTC 账本量=%.4f 应≈0.5", lqty["BTC"])
	}
	if qex == nil || uex == nil {
		t.Fatal("豁免表 nil——读径应返空图非 nil")
	}
	_ = time.Now
}
