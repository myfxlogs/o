// ccy_test.go —— O-70630 BTC 锁仓币桩锚：notionalSz 币本位裁定
// （spot 折算/显式透传）+BTC 摆渡币种化（funding↔trading BTC 额）
// +非 USDT 无赎回缝 fail-closed+余额确认闸币种化。
package dcdexec

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
)

// btcFixture BTC 锁仓币产品行（notionalCcy=BTC+spot 折算原料——
// 其余同 redeemFixture 闸放行先例）。
func btcFixture(t *testing.T, spot float64) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	pid := "BTC-USDT-270625-85000-C"
	if _, err := pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,strike,spot,raw)
		VALUES(now(),'okx','dcd','BTC-USDT',$1,'C',85000,$2,'{"notionalCcy":"BTC","quoteCcy":"USDT"}')`, pid, spot); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx','BTC-USDT',80000)
		 ON CONFLICT(venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"risk.max_exposure_usd": "1000000000",
		"risk.max_notional_usd": "1000000000", // notional_cap 闸放行（本桩面验币种径非闸判据）
	} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text))
			 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	return ctx, pool
}

func btcDeps(t *testing.T, pool *pgxpool.Pool) Deps {
	t.Helper()
	cfg := config.New(pool)
	if err := cfg.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return Deps{Pool: pool, Gate: risk.NewGate(pool, cfg).WithEquity(
		func(context.Context, string) (float64, error) { return 1e6, nil }),
		ConfirmWait: 50e6, ConfirmEvery: 10e6} // 纳秒——confirm 闸桩测短窗防真睡
}

func btcSpec() Spec {
	return Spec{StrategyRef: 1, Venue: "okx", InstID: "BTC-USDT-270625-85000-C",
		Direction: "C", Template: "dcd_call", NotionalUSD: 4000}
}

// 锚①：BTC 锁仓币+空 NotionalSz→spot 折算——NotionalUSD=4000/spot=80000
// =0.05 BTC，quote 三参实收 BTC 额非 USD 值（旧径 47k 倍超额病灶根修）；
// funding BTC 够数直通无摆渡；腿标=dcd_call_sell covered call 如实分记。
func TestDcdExecBtcNotionalSzAuto(t *testing.T) {
	ctx, pool := btcFixture(t, 80000)
	v := &stubVenue{avail: 0.05}
	execID, err := Open(ctx, btcDeps(t, pool), v, btcSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if execID == 0 {
		t.Fatal("execID 应非零")
	}
	if len(v.quoteSz) != 1 || v.quoteSz[0] != "0.05" || v.quoteCcy[0] != "BTC" {
		t.Fatalf("quote 实参应 BTC 0.05: sz=%v ccy=%v", v.quoteSz, v.quoteCcy)
	}
	if len(v.transfers) != 0 {
		t.Fatalf("funding 够数应零摆渡: %+v", v.transfers)
	}
	if v.tradeCalls != 1 {
		t.Fatalf("DcdTrade 应被调一次: %d", v.tradeCalls)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("exec 终态应 open: %s", state)
	}
	// 腿标实证：covered call 卖权形入闸决策记录（dcd_call_sell 非 buy）。
	var legs string
	if err := pool.QueryRow(ctx, `SELECT intent::text FROM fin_risk_decision
		WHERE decision_id=(SELECT decision_id FROM fin_execution WHERE id=$1)`, execID).Scan(&legs); err != nil {
		t.Logf("decision legs 读面跳过: %v", err)
	} else if !strings.Contains(legs, "dcd_call_sell") {
		t.Fatalf("covered call 腿标应 dcd_call_sell: %s", legs)
	}
}

// 锚②：BTC 摆渡币种化——funding=0.01/trading=0.05 need=0.05：
// deficit≈0.04+1e-8 缓冲→AssetTransfer BTC trading→funding；
// 余额确认闸币种化（FundingAvail 实收 BTC 币）。
func TestDcdExecBtcFerry(t *testing.T) {
	ctx, pool := btcFixture(t, 80000)
	v := &stubVenue{avail: 0.01, tradAvail: 0.05}
	execID, err := Open(ctx, btcDeps(t, pool), v, btcSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(v.transfers) != 1 {
		t.Fatalf("应一次 BTC 摆渡: %+v", v.transfers)
	}
	tr := v.transfers[0]
	wantAmt := 0.04 + 1e-8 // deficit(0.05-0.01-1e-9≈0.04)+buffer 1e-8
	if tr.ccy != "BTC" || tr.from != AcctTrading || tr.to != AcctFunding ||
		math.Abs(tr.amt-wantAmt) > 1e-6 {
		t.Fatalf("BTC 摆渡额/户向错: %+v want≈%.8f", tr, wantAmt)
	}
	// FundingAvail 币种实参=BTC（初读+确认闸复读全 BTC）。
	for _, c := range v.availCcy {
		if c != "BTC" {
			t.Fatalf("FundingAvail 币种应全 BTC: %v", v.availCcy)
		}
	}
	if v.tradeCalls != 1 {
		t.Fatalf("DcdTrade 应被调一次: %d", v.tradeCalls)
	}
	// O-70660 在途挂账币种化随块迁入锚：BTC 摆渡受理→fin_transit_hold
	// ccy='BTC' amt=币本位（币量 NAV 逐币计数口径同构——USDT 径原值）。
	var holds int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_transit_hold
		WHERE ccy='BTC' AND until>now()`).Scan(&holds); err != nil || holds != 1 {
		t.Fatalf("BTC 在途挂账应恰 1 行未到期: holds=%d err=%v", holds, err)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("exec 终态应 open: %s", state)
	}
}

// 锚③：BTC trading 余不足=资金面真缺口——无 USDT 赎回缝可走
// fail-closed：exec=failed、AssetTransfer/DcdTrade 零调用（禁臆赎
// 他币/禁盲摆——venue 不收必遭拒的摆渡单）。
func TestDcdExecBtcTradingShortFailClosed(t *testing.T) {
	ctx, pool := btcFixture(t, 80000)
	v := &stubVenue{avail: 0.0, tradAvail: 0.01} // need 0.05 缺口 0.04>trad 0.01
	execID, err := Open(ctx, btcDeps(t, pool), v, btcSpec())
	if err == nil {
		t.Fatal("trading 不足应上抛")
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "failed" {
		t.Fatalf("exec 态应 failed: %s", state)
	}
	if len(v.transfers) != 0 || v.tradeCalls != 0 {
		t.Fatalf("资金缺口应零摆渡零发单: transfers=%v trade=%d", v.transfers, v.tradeCalls)
	}
}

// 锚⑤：O-70630E riskcap 缩水×显式 sz 脱耦——f_active 配键激活后
// rc.Eff<Want 时显式 NotionalSz 按 Eff/Want 比例重算截 8dp（旧径
// 透传=venue 实单>批准/泊账额=帽越单）；exec/quote/台账三面同额。
func TestDcdExecBtcRiskcapShrinkRecompute(t *testing.T) {
	ctx, pool := btcFixture(t, 80000)
	// 帽激活面：dcd_call.f_active=0.05（fin_0378 种子基线显式覆写
	// 防值域漂移）+NAV=10000→n_cap=floor(10000×0.05/10)=50→capN=$500
	// <Want=4000→Eff=500（r_unit/uNot=dcd_call 族口径 $10，fin_0309
	// 种子在案）。
	for k, v := range map[string]string{
		"riskunit.fam.dcd_call.f_active": "0.05",
	} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text))
			 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM md_equity_curve`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO md_equity_curve(venue,ccy,equity,src,ts)
		 VALUES('ledger','USDT',10000,'report_daily',now())`); err != nil {
		t.Fatal(err)
	}
	v := &stubVenue{avail: 0.02}
	spec := btcSpec()        // NotionalUSD=4000 Want
	spec.NotionalSz = "0.05" // 候选期预折=4000/80000（wantUSD 锚）
	execID, err := Open(ctx, btcDeps(t, pool), v, spec)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// 重算锚：sz=0.05×500/4000=0.00625 截 8dp——非透传旧值 0.05。
	if len(v.quoteSz) != 1 || v.quoteSz[0] != "0.00625" {
		t.Fatalf("quote 应收重算 sz=0.00625（帽越单根修实证）: %v", v.quoteSz)
	}
	// 台账同额锚：exec notional_usd=Eff=500 非 Want=4000。
	var notional float64
	if err := pool.QueryRow(ctx, `SELECT notional_usd FROM fin_execution WHERE id=$1`, execID).Scan(&notional); err != nil {
		t.Fatal(err)
	}
	if notional != 500 {
		t.Fatalf("exec notional=%.2f want 500（rc.Eff 部署额）", notional)
	}
}

// 锚⑥：resolveNotionalSz 缩水三态纯函数锚——未缩水显式 sz 直通/
// 缩水比例重算截 8dp/重算截零 fail-closed（零名义单禁部署）。
func TestResolveNotionalSzShrinkDecouple(t *testing.T) {
	ctx := context.Background()
	// 未缩水（Eff==Want）→显式 sz 原值直通零漂移
	sz, err := resolveNotionalSz(ctx, nil, Spec{NotionalUSD: 4000, NotionalSz: "0.05"}, "BTC", 4000)
	if err != nil || sz != "0.05" {
		t.Fatalf("未缩水直通 sz=%q err=%v want 0.05", sz, err)
	}
	// 缩水→比例重算截 8dp（0.05×500/4000=0.00625）
	sz, err = resolveNotionalSz(ctx, nil, Spec{NotionalUSD: 500, NotionalSz: "0.05"}, "BTC", 4000)
	if err != nil || sz != "0.00625" {
		t.Fatalf("缩水重算 sz=%q err=%v want 0.00625", sz, err)
	}
	// 截零→fail-closed（重算后 8dp 截为 0=零名义单禁部署）
	if _, err = resolveNotionalSz(ctx, nil,
		Spec{NotionalUSD: 0.0001, NotionalSz: "0.05"}, "BTC", 4000); err == nil {
		t.Fatal("重算截零应 fail-closed 报错")
	}
}

// 锚④：Spec.NotionalSz 显式给=直通（tier2 BTC 臂按候选新鲜 spot
// 预折径——产品 spot 缺位也不折算不臆造；quote 实收显式串）。
func TestDcdExecBtcExplicitNotionalSz(t *testing.T) {
	ctx, pool := btcFixture(t, 80000)
	v := &stubVenue{avail: 0.02}
	spec := btcSpec()
	spec.NotionalSz = "0.02"
	execID, err := Open(ctx, btcDeps(t, pool), v, spec)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if execID == 0 {
		t.Fatal("execID 应非零")
	}
	if len(v.quoteSz) != 1 || v.quoteSz[0] != "0.02" {
		t.Fatalf("quote 应收显式 notionalSz=0.02: %v", v.quoteSz)
	}
	if v.tradeCalls != 1 {
		t.Fatalf("DcdTrade 应被调一次: %d", v.tradeCalls)
	}
}
