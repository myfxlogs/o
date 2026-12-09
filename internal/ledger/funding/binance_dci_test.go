// binance_dci_test.go —— O-49274 锚测：DCI 结算推导纯函数面
// （行权判定/币对定价候选/在持态分类——簿记写径由 Scan 级测覆盖）。
// O-52774：账本纪元律+陈旧度相对结算时点+滞留升件六锚（幽灵敞口根修）。
package funding

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger"
)

// TestDCIExercised 行权判定锚：CALL=fixing≥strike Sell High；
// PUT=fixing≤strike Buy Low（Binance DCI 钉口径）。
func TestDCIExercised(t *testing.T) {
	cases := []struct {
		opt    string
		strike float64
		fixing float64
		want   bool
	}{
		{"CALL", 100000, 105000, true}, // 涨过行权价=卖高成交
		{"CALL", 100000, 95000, false}, // 未过=不行权拿回币+息
		{"CALL", 100000, 100000, true}, // 平值=≥ 行权（钉口径）
		{"PUT", 100000, 95000, true},   // 跌破=买低成交
		{"PUT", 100000, 105000, false}, // 未破=不行权
		{"PUT", 100000, 100000, true},  // 平值=≤ 行权
	}
	for _, c := range cases {
		if got := dciExercised(c.opt, c.strike, c.fixing); got != c.want {
			t.Errorf("%s strike=%v fixing=%v: got %v want %v",
				c.opt, c.strike, c.fixing, got, c.want)
		}
	}
}

// TestDCIPairCandidates 币对定价候选锚：稳定币侧归一 USDT 族——
// 双稳币/双非稳币=空集 fail-closed 不臆造汇率。
func TestDCIPairCandidates(t *testing.T) {
	cases := []struct {
		invest, exercised string
		want              []string
	}{
		{"USDT", "BTC", []string{"BTC-USDT", "BTC-USDT-SWAP", "BTC-USD"}},
		{"BTC", "USDT", []string{"BTC-USDT", "BTC-USDT-SWAP", "BTC-USD"}},
		{"USD", "ETH", []string{"ETH-USDT", "ETH-USDT-SWAP", "ETH-USD"}},
		{"USDT", "USDC", nil}, // 双稳币——strike=1 无需定价但面拒
		{"BTC", "ETH", nil},   // 双非稳币——无法单对定价
		{"", "BTC", nil},      // invest 缺席=双非稳币同型拒
	}
	for _, c := range cases {
		got := dciPairCandidates(c.invest, c.exercised)
		if len(got) != len(c.want) {
			t.Errorf("%s/%s: got %v want %v", c.invest, c.exercised, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s/%s[%d]: got %s want %s", c.invest, c.exercised, i, got[i], c.want[i])
			}
		}
	}
}

// TestDCIInFlight 在持态分类锚：PENDING/PURCHASE_SUCCESS/SETTLING=
// 资金锁仓该簿；SETTLED/REFUND_*/PURCHASE_FAIL 另径。
func TestDCIInFlight(t *testing.T) {
	for _, st := range []string{"PENDING", "PURCHASE_SUCCESS", "SETTLING"} {
		if !dciInFlight(st) {
			t.Errorf("%s 应在持", st)
		}
	}
	for _, st := range []string{"SETTLED", "REFUND_SUCCESS", "REFUNDING", "PURCHASE_FAIL", ""} {
		if dciInFlight(st) {
			t.Errorf("%s 不应在持", st)
		}
	}
}

// ── O-52774 幽灵敞口根修六锚 ──────────────────────────────────────────

// fakeBinanceDCISrc DCI 持仓桩（入金/出金面复用 fakeBinanceSrc 空集）。
type fakeBinanceDCISrc struct {
	fakeBinanceSrc
	pos []BinanceDCIPosition
}

func (f fakeBinanceDCISrc) DCIPositions(context.Context) ([]BinanceDCIPosition, error) {
	return f.pos, nil
}

// seedBinanceEpoch 账纪元锚（venue 入册时点——生产实证值 2026-11-30
// 01:00:46Z 同款；测试内显式 created_at 控制纪元线）。
func seedBinanceEpoch(t *testing.T, ctx context.Context, pool *pgxpool.Pool, epoch time.Time) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_roster
		(venue,proto,cred_ns,login,roles,state,alias,created_at)
		VALUES('binance','cex','binance',NULL,'{collect}','active','Binance',$1)
		ON CONFLICT(venue) DO UPDATE SET created_at=EXCLUDED.created_at`, epoch); err != nil {
		t.Fatal(err)
	}
}

var dciEpochT = time.Date(2026, 11, 30, 1, 0, 46, 0, time.UTC)

// mkDCIPos 造仓行（USDT 申购 BTC 备兑——PUT Buy Low；settleDate 可调）。
func mkDCIPos(ref string, status string, settle time.Time) BinanceDCIPosition {
	return BinanceDCIPosition{
		Ref: ref, InvestCoin: "USDT", ExercisedCoin: "BTC",
		SubAmt: 358, Strike: 100000, DurationDays: 14,
		SettleDate: settle, Status: status, APR: 0.05,
		PurchaseEnd: settle.Add(-14 * 24 * time.Hour),
		OptionType:  "PUT",
		Raw:         json.RawMessage(`{"positionId":"` + ref + `"}`),
	}
}

// 锚①：纪元前+无基线→整单跳过零写（fin_risk_decision/fin_cashflow
// 零新增——史单不属本账期；旧码红：会建 dcd_baseline+dcd_out）。
func TestDCIPreEpochSkipNoBaseline(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	seedBinanceEpoch(t, ctx, pool, dciEpochT)
	pre := time.Date(2026, 10, 15, 8, 0, 0, 0, time.UTC) // 纪元前 46 天
	sc := NewBinanceScanner(pool, fakeBinanceDCISrc{pos: []BinanceDCIPosition{
		mkDCIPos("18549966", "SETTLED", pre),
	}})
	if _, err := sc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	var creds, flows int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'ordId'='bnd-dci-18549966'`).Scan(&creds)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE venue='binance'`).Scan(&flows)
	if creds != 0 || flows != 0 {
		t.Fatalf("纪元前无基线应零写: creds=%d flows=%d", creds, flows)
	}
}

// 锚②：纪元前+有基线无结算→恰增 1 行 dcd_settle（VOID_PRE_EPOCH/
// ccy=”）+1 行 dcd_in(+SubAmt)，零 trade_pnl；再跑一拍零新增；
// 基线退役（DcdBaselineAmt/fin_position_view 不再含该 ordId）；
// FundCcy 不新增 binance:funding/earn 键（幽灵敞口清账全链证）。
func TestDCIPreEpochVoidSettle(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	pre := time.Date(2026, 10, 15, 8, 0, 0, 0, time.UTC)
	p := mkDCIPos("18549966", "SETTLED", pre)
	sc := NewBinanceScanner(pool, fakeBinanceDCISrc{pos: []BinanceDCIPosition{p}})
	// 存量病灶形=纪元判定前已落基线（生产四单同形——先补基线后
	// 结算 fail-closed 滞留）。
	if err := sc.ensureDCIBaseline(ctx, p, "bnd-dci-18549966"); err != nil {
		t.Fatal(err)
	}
	seedBinanceEpoch(t, ctx, pool, dciEpochT)
	if _, err := sc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	// 作废结算凭据形锚：ccy=''（防 FundCcy 扩基金币域）+amt=0+
	// settleStatus=VOID_PRE_EPOCH+void_reason/void_amt 在案。
	var ccy, settleStatus, voidReason string
	var amt float64
	if err := pool.QueryRow(ctx, `SELECT intent->>'ccy',
		intent->>'settleStatus', intent->>'void_reason',
		(intent->>'amt')::numeric FROM fin_risk_decision
		WHERE intent->>'op'='dcd_settle' AND intent->>'ordId'='bnd-dci-18549966'`).
		Scan(&ccy, &settleStatus, &voidReason, &amt); err != nil {
		t.Fatalf("作废结算凭据缺: %v", err)
	}
	if ccy != "" || settleStatus != "VOID_PRE_EPOCH" ||
		voidReason != "pre_epoch_history" || amt != 0 {
		t.Fatalf("作废凭据形错 ccy=%q status=%s reason=%s amt=%v",
			ccy, settleStatus, voidReason, amt)
	}
	// dcd_in 本金腿=+SubAmt InvestCoin（与既有 dcd_out −358 互抵）；
	// 息腿不写（纪元前收益不属本账期）。
	var inAmt float64
	if err := pool.QueryRow(ctx, `SELECT amount FROM fin_cashflow
		WHERE kind='dcd_in' AND venue='binance' AND ccy='USDT'`).Scan(&inAmt); err != nil {
		t.Fatalf("dcd_in 腿缺: %v", err)
	}
	if inAmt != 358 {
		t.Fatalf("dcd_in 应=+358（本金互抵）: %v", inAmt)
	}
	var pnl int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE kind='trade_pnl' AND venue='binance'`).Scan(&pnl)
	if pnl != 0 {
		t.Fatalf("纪元前息腿禁臆造: trade_pnl=%d", pnl)
	}
	// 幂等：再跑一拍零新增。
	var before int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision`).Scan(&before)
	if _, err := sc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	var after, flowsAfter int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision`).Scan(&after)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow WHERE venue='binance'`).Scan(&flowsAfter)
	if after != before || flowsAfter != 2 { // dcd_out+dcd_in 两腿净零
		t.Fatalf("重拍应零新增: creds %d→%d flows=%d", before, after, flowsAfter)
	}
	// 基线退役三面证：DcdBaselineAmt 不含该 ordId（唯一基线已结算）；
	// fin_position_view kind='dcd' 无 binance 行；FundCcy 无
	// binance:funding/earn×USDT 新键（ccy='' 不注册回款域）。
	base, err := ledger.DcdBaselineAmt(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := base[[2]string{"binance", "USDT"}]; ok {
		t.Fatalf("基线应退役（dcd_settle 在册）: %v", base)
	}
	var phantoms int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_position_view
		WHERE kind='dcd' AND venue='binance'`).Scan(&phantoms)
	if phantoms != 0 {
		t.Fatalf("幽灵持仓应清: fin_position_view dcd 行=%d", phantoms)
	}
	fc, err := ledger.FundCcy(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if fc[[2]string{"binance:funding", "USDT"}] || fc[[2]string{"binance:earn", "USDT"}] {
		t.Fatalf("作废凭据 ccy='' 不得注册回款域: %v", fc)
	}
}

// 锚③：纪元内 SETTLED+结算时点有 tick 而该 tick 距今>72h（迟簿场景）
// →旧码「陈旧超窗」红，新码正常结算（本金+息腿齐——陈旧度量相对
// settleTs 非相对 now）。
func TestDCIStaleFixingRelativeToSettle(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	// 纪元线=入场前（settle>epoch 保纪元内——epoch 钉 settle 前一周
	// 防「现在」漂过固定纪元线使测试不自证）。
	settle := time.Now().UTC().Add(-96 * time.Hour) // 纪元内、距今 4 天
	seedBinanceEpoch(t, ctx, pool, settle.Add(-7*24*time.Hour))
	// 结算时点前 1h tick 完好（距今 ~97h>72h——旧码恒超窗病灶现场）。
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES($1,'binance','BTC-USDT',95000)`, settle.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	p := mkDCIPos("18550000", "SETTLED", settle) // PUT strike=100000 fixing=95000 行权
	sc := NewBinanceScanner(pool, fakeBinanceDCISrc{pos: []BinanceDCIPosition{p}})
	if _, err := sc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	var ccy, st string
	var amt float64
	if err := pool.QueryRow(ctx, `SELECT intent->>'ccy',intent->>'settleStatus',
		(intent->>'amt')::numeric FROM fin_risk_decision
		WHERE intent->>'op'='dcd_settle' AND intent->>'ordId'='bnd-dci-18550000'`).
		Scan(&ccy, &st, &amt); err != nil {
		t.Fatalf("迟簿仓应正常结算（陈旧量相对 settleTs）: %v", err)
	}
	if ccy != "BTC" || st != "SETTLED" || amt <= 0 {
		t.Fatalf("结算凭据形错 ccy=%s status=%s amt=%v", ccy, st, amt)
	}
	var legs int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE venue='binance' AND kind IN ('dcd_in','trade_pnl')`).Scan(&legs)
	if legs != 2 {
		t.Fatalf("本金+息腿应齐: legs=%d", legs)
	}
}

// 锚④：纪元内 SETTLED+无 tick→仍不簿（fail-closed 不动）；settleDate
// 超 24h→升件恰一次，再拍不重升（静默重试环出口）。
func TestDCISettleStuckEsc(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	settle := time.Now().UTC().Add(-48 * time.Hour) // 纪元内、滞留>24h
	seedBinanceEpoch(t, ctx, pool, settle.Add(-7*24*time.Hour))
	p := mkDCIPos("18550001", "SETTLED", settle)
	sc := NewBinanceScanner(pool, fakeBinanceDCISrc{pos: []BinanceDCIPosition{p}})
	if _, err := sc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	var settleCreds int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'op'='dcd_settle' AND intent->>'ordId'='bnd-dci-18550001'`).Scan(&settleCreds)
	if settleCreds != 0 {
		t.Fatal("无 tick 应仍不簿（fail-closed 不放宽）")
	}
	var esc int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='dci_settle_stuck'
		AND esc_scope='bnd-dci-18550001'`).Scan(&esc)
	if esc != 1 {
		t.Fatalf("滞留>24h 应升件恰一次: %d", esc)
	}
	if _, err := sc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='dci_settle_stuck'
		AND esc_scope='bnd-dci-18550001'`).Scan(&esc)
	if esc != 1 {
		t.Fatalf("同 scope 未销不重升: %d", esc)
	}
}

// 锚⑤：epoch 读败/名册无行→不走 (a)(b)（现状行为——纪元前仓照走
// 补基线+结算试径 fail-closed，不猜纪元）。
func TestDCIEpochMissingFallback(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	// 不 seedBinanceEpoch——名册无 binance 行=纪元不可判。
	pre := time.Date(2026, 10, 15, 8, 0, 0, 0, time.UTC)
	sc := NewBinanceScanner(pool, fakeBinanceDCISrc{pos: []BinanceDCIPosition{
		mkDCIPos("18549966", "SETTLED", pre),
	}})
	if _, err := sc.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	var base int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'op'='dcd_baseline' AND intent->>'ordId'='bnd-dci-18549966'`).Scan(&base)
	if base != 1 {
		t.Fatalf("纪元不可判应落现状径（补基线不跳过）: base=%d", base)
	}
}
