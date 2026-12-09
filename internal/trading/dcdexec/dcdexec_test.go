// dcdexec_test.go —— O-CAP1 桩锚：dcdexec 前置赎回缝（工单#20484——
// trading 不足 deficit 时 Deps.Redeem 先赎储蓄回拢再摆渡；
// 赎回败 fail-closed exec=failed 且 DcdTrade 零调用；
// Redeem=nil 旧径逐字不变）。
package dcdexec

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

// stubVenue dcdexec.Venue 七缝伪件——funding 余/摆渡/trade/status 全控。
// availFn 注入序（O-70620 余额确认闸测面——落账迟滞/读败/恒不足全控；
// call 序=FundingAvail 调用序，nil=回 avail 常量旧径）。
type stubVenue struct {
	avail       float64
	availErr    error
	tradAvail   float64
	tradErr     error
	availFn     func(call int) (float64, error)
	availCalls  int
	availCcy    []string // O-70630：FundingAvail 调用币种序（币种化闸桩证）
	quoteSz     []string // O-70630：DcdQuote notionalSz 实参录（币本位锚）
	quoteCcy    []string
	transfers   []transferCall
	transferErr error
	tradeCalls  int
	tradeErr    error
	tradeRaw    json.RawMessage
	statusCalls int
	statusState string // O-70670：order-status 态注入（""=LIVE 旧径）
}

type transferCall struct {
	ccy, from, to string
	amt           float64
}

func (s *stubVenue) DcdQuote(_ context.Context, _, notionalSz, notionalCcy string) (string, error) {
	s.quoteSz = append(s.quoteSz, notionalSz)
	s.quoteCcy = append(s.quoteCcy, notionalCcy)
	return "Q1", nil
}
func (s *stubVenue) DcdTrade(context.Context, string) (json.RawMessage, error) {
	s.tradeCalls++
	if s.tradeErr != nil {
		return nil, s.tradeErr
	}
	if s.tradeRaw != nil {
		return s.tradeRaw, nil
	}
	return json.RawMessage(`[{"ordId":"O1","sCode":"0"}]`), nil
}
func (s *stubVenue) DcdOrderStatus(context.Context, string) (json.RawMessage, error) {
	s.statusCalls++
	st := s.statusState
	if st == "" {
		st = "LIVE"
	}
	return json.RawMessage(`[{"state":"` + st + `"}]`), nil
}
func (s *stubVenue) FundingAvail(_ context.Context, ccy string) (float64, error) {
	s.availCalls++
	s.availCcy = append(s.availCcy, ccy)
	if s.availFn != nil {
		return s.availFn(s.availCalls)
	}
	return s.avail, s.availErr
}
func (s *stubVenue) TradingAvailBal(context.Context, string) (float64, error) {
	return s.tradAvail, s.tradErr
}
func (s *stubVenue) AssetTransfer(_ context.Context, ccy string, amt float64, from, to string) (string, string, error) {
	s.transfers = append(s.transfers, transferCall{ccy, from, to, amt})
	if s.transferErr == nil {
		s.avail += amt // O-70620：摆渡成=venue 即时入账桩（迟滞面归 availFn 注入测）
	}
	return "cl1", "tr1", s.transferErr
}
func (s *stubVenue) AssetTransferState(context.Context, string, string) (string, error) {
	return "success", nil
}

// redeemFixture 迁移+产品行（notionalCcy=USDT——进摆渡域）+闸放行种子
// （同 open_dcd_reject_test 先例：exposure 阈放宽+BTC tick 供估值径
// ——本桩面只验赎回序非闸判据）。
func redeemFixture(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	pid := "BTC-USDT-261225-95000-C"
	if _, err := pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,raw)
		VALUES(now(),'okx','dcd','BTC-USDT',$1,'C','{"notionalCcy":"USDT"}')`, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx','BTC-USDT',100000)
		 ON CONFLICT(venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('risk.max_exposure_usd',to_jsonb('1000000000'::text))
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	return ctx, pool
}

func redeemSpec() Spec {
	return Spec{StrategyRef: 1, Venue: "okx", InstID: "BTC-USDT-261225-95000-C",
		Direction: "long_call", Template: "dcd_call", NotionalUSD: 100}
}

// redeemDeps 闸装配（equity 注入大额放行——同 dcdRejectFixture 先例）。
func redeemDeps(t *testing.T, pool *pgxpool.Pool, redeem func(context.Context, float64) error) Deps {
	t.Helper()
	cfg := config.New(pool)
	if err := cfg.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return Deps{Pool: pool, Gate: risk.NewGate(pool, cfg).WithEquity(
		func(context.Context, string) (float64, error) { return 1e6, nil }), Redeem: redeem}
}

// 锚①②：deficit=100-30=70——摆渡额=deficit+0.01 顶高=70.01；
// trading 余=0<amt→Redeem 以缺口 amt-tradAvail=70.01 被调（勿自乘），
// 被调后摆渡 AssetTransfer("USDT",70.01,trading→funding) 照发，全链
// 走到 DcdTrade 定态 open。
func TestDcdExecRedeemBeforeTransfer(t *testing.T) {
	v := &stubVenue{avail: 30}
	ctx, pool := redeemFixture(t)
	var gotAmt float64
	var gotCalls int
	d := redeemDeps(t, pool, func(_ context.Context, usdAmt float64) error {
		gotCalls++
		gotAmt = usdAmt
		return nil
	})
	execID, err := Open(ctx, d, v, redeemSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if execID == 0 {
		t.Fatal("execID 应非零")
	}
	if gotCalls != 1 || gotAmt != 70.01 {
		t.Fatalf("Redeem 应以缺口 amt-tradAvail=70.01 被调一次: calls=%d amt=%v", gotCalls, gotAmt)
	}
	if len(v.transfers) != 1 || v.transfers[0].amt != 70.01 ||
		v.transfers[0].ccy != "USDT" || v.transfers[0].from != AcctTrading || v.transfers[0].to != AcctFunding {
		t.Fatalf("摆渡应照发 USDT 70.01 trading→funding: %+v", v.transfers)
	}
	if v.tradeCalls != 1 {
		t.Fatalf("DcdTrade 应被调一次: %d", v.tradeCalls)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("exec 终态应 open（LIVE 对拍）: %s", state)
	}
}

// 锚③：Redeem 返错→fin_execution state='failed' 且 DcdTrade 零调用
// （fail-closed——钱径半成不摆不盲动）。
func TestDcdExecRedeemFailClosed(t *testing.T) {
	v := &stubVenue{avail: 30}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, func(context.Context, float64) error {
		return errors.New("earn redeem 划转败")
	})
	execID, err := Open(ctx, d, v, redeemSpec())
	if err == nil {
		t.Fatal("Redeem 败应上抛")
	}
	if execID == 0 {
		t.Fatal("execID 应非零（intent 行已落）")
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "failed" {
		t.Fatalf("exec 态应 failed: %s", state)
	}
	if v.tradeCalls != 0 {
		t.Fatalf("赎回败 DcdTrade 应零调用: %d", v.tradeCalls)
	}
	if len(v.transfers) != 0 {
		t.Fatalf("赎回败摆渡应零调用: %+v", v.transfers)
	}
}

// 锚④：Redeem=nil→摆渡径照走（顶高额 70.01 直发），零赎回调用面
// （dcdSim 缝/未装配零影响——preRedeem nil 缝即放行）。
func TestDcdExecRedeemNilOldPath(t *testing.T) {
	v := &stubVenue{avail: 30}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	execID, err := Open(ctx, d, v, redeemSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(v.transfers) != 1 || v.transfers[0].amt != 70.01 {
		t.Fatalf("摆渡应照发顶高额 deficit+0.01=70.01: %+v", v.transfers)
	}
	if v.tradeCalls != 1 {
		t.Fatalf("旧径 DcdTrade 应被调: %d", v.tradeCalls)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("exec 终态应 open: %s", state)
	}
}

// 锚⑤：trading 自足判据——tradAvail≥amt 免走 Earn 赎回绕行（exec#1725-34
// 实证：尘额 deficit 走 redeem 0.0000 撞 venue 51000 fail-closed 连杀；
// trading 户有钱时赎回纯属多余风险面）。
func TestDcdExecTradingSelfSufficientSkipsRedeem(t *testing.T) {
	v := &stubVenue{avail: 30, tradAvail: 1e6}
	ctx, pool := redeemFixture(t)
	var gotCalls int
	d := redeemDeps(t, pool, func(context.Context, float64) error {
		gotCalls++
		return nil
	})
	execID, err := Open(ctx, d, v, redeemSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if execID == 0 {
		t.Fatal("execID 应非零")
	}
	if gotCalls != 0 {
		t.Fatalf("trading 自足 Redeem 应零调用: %d", gotCalls)
	}
	if len(v.transfers) != 1 || v.transfers[0].amt != 70.01 {
		t.Fatalf("摆渡应照发顶高额 70.01: %+v", v.transfers)
	}
	if v.tradeCalls != 1 {
		t.Fatalf("DcdTrade 应被调一次: %d", v.tradeCalls)
	}
	// O-70660：摆渡受理→在途挂账落 fin_transit_hold（币量 NAV 读面
	// 回加源——瞬盲归零件；until>now() 未到期=在途窗覆盖）。
	var holds int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_transit_hold
		WHERE ccy='USDT' AND amt=70.01 AND until>now()`).Scan(&holds); err != nil || holds != 1 {
		t.Fatalf("在途挂账应恰 1 行未到期: holds=%d err=%v", holds, err)
	}
}

// 锚⑥：trading 部分覆盖——tradAvail=50<amt=70.01→Redeem 只收缺口
// 20.01（勿全额赎回空转 Earn）。
func TestDcdExecTradingPartialRedeemGap(t *testing.T) {
	v := &stubVenue{avail: 30, tradAvail: 50}
	ctx, pool := redeemFixture(t)
	var gotAmt float64
	var gotCalls int
	d := redeemDeps(t, pool, func(_ context.Context, usdAmt float64) error {
		gotCalls++
		gotAmt = usdAmt
		return nil
	})
	if _, err := Open(ctx, d, v, redeemSpec()); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if gotCalls != 1 || math.Abs(gotAmt-20.01) > 1e-9 {
		t.Fatalf("Redeem 应以缺口 amt-tradAvail=20.01 被调: calls=%d amt=%v", gotCalls, gotAmt)
	}
}

// 锚⑦：尘额 deficit 顶高摆渡——avail=99.99999999758 vs need=100
// （exec#1736 实证形：funding 落账恒差 2.4e-9→51736 死循环）。
// deficit=2.4e-9>0 进摆渡径，amt=deficit+0.01≈0.01=minInternal 面额，
// trading 自足免赎回，摆渡照发——落账 funding≥notional 自愈向。
func TestDcdExecDustDeficitTopUp(t *testing.T) {
	v := &stubVenue{avail: 99.99999999758, tradAvail: 1e6}
	ctx, pool := redeemFixture(t)
	var gotCalls int
	d := redeemDeps(t, pool, func(context.Context, float64) error {
		gotCalls++
		return nil
	})
	execID, err := Open(ctx, d, v, redeemSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if execID == 0 {
		t.Fatal("execID 应非零")
	}
	if gotCalls != 0 {
		t.Fatalf("尘额缺口 trading 自足 Redeem 应零调用: %d", gotCalls)
	}
	if len(v.transfers) != 1 {
		t.Fatalf("尘额缺口摆渡应照发一笔: %+v", v.transfers)
	}
	amt := v.transfers[0].amt
	if amt < 0.01 || amt > 0.02 {
		t.Fatalf("尘额摆渡额应≈0.01 顶高面额: %v", amt)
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
}

// 锚⑧：DcdTrade venue 业务终拒=定态无单→failed 不歧态势（exec#1680-1738
// 七连 51736 幻影 ambiguous 吞幂等预算面 3150 USDT 实证——APIError 拒
// 因=venue 已裁单未建，ambiguous 只留给传输/超时真歧态势）。
func TestDcdExecTradeVenueRejectFailed(t *testing.T) {
	v := &stubVenue{avail: 1e9, tradeErr: &okxexec.APIError{Code: "51736", Msg: "Insufficient balance"}}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	execID, err := Open(ctx, d, v, redeemSpec())
	if err == nil {
		t.Fatal("venue 终拒应上抛")
	}
	if execID == 0 {
		t.Fatal("execID 应非零")
	}
	var state, vc string
	if err := pool.QueryRow(ctx, `SELECT state, COALESCE(venue_err_code,'') FROM fin_execution WHERE id=$1`, execID).Scan(&state, &vc); err != nil {
		t.Fatal(err)
	}
	if state != "failed" {
		t.Fatalf("venue 终拒 exec 态应 failed 非 ambiguous: %s", state)
	}
	if vc != "51736" {
		t.Fatalf("拒因码应落 51736: %q", vc)
	}
}

// 锚⑨：DcdTrade 传输败=真歧态势→ambiguous（禁补单律不变——非
// APIError 传输/超时族才走此径）。
func TestDcdExecTradeTransportAmbiguous(t *testing.T) {
	v := &stubVenue{avail: 1e9, tradeErr: errors.New("dial tcp: i/o timeout")}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	execID, err := Open(ctx, d, v, redeemSpec())
	if err == nil {
		t.Fatal("传输败应上抛")
	}
	if execID == 0 {
		t.Fatal("execID 应非零")
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "ambiguous" {
		t.Fatalf("传输败 exec 态应 ambiguous: %s", state)
	}
}

// 锚⑩ O-70670：order-status INITIAL=新单受理仓位建立中=成交实证
// （venue order-history LIVE 持仓实锤 exec#1758/59/67 三笔 $450 曾全误判
// 歧态）——全谱七态+拼写变体映射表锚，未载态仍空串让位（禁默认 open）。
func TestExecStateFullSpectrum(t *testing.T) {
	cases := map[string]string{
		"INITIAL": "open", "LIVE": "open",
		"PENDING_SETTLE": "open", "PENDING_REDEEM": "open",
		"SETTLED": "closed", "REDEEMED": "closed",
		"REJECTED": "failed", "CANCELLED": "failed", "CANCELED": "failed",
		"initial": "open", " live ": "open", // 小写/空白 dialect 归一
		"FOO_BAR": "", "": "",
	}
	for in, want := range cases {
		if got := ExecState(in); got != want {
			t.Fatalf("ExecState(%q)=%q want %q", in, got, want)
		}
	}
}

// 锚⑪ O-70670 端到端：order-status 返回 INITIAL（trade 即受理真形）——
// exec 定态 open+venue_ord_id 落账+fin_position 仓行落位（旧径未载映射
// →ambiguous 仓行回滚=venue 持仓账外孤儿面根修锚）。
func TestDcdExecOrderStatusInitialOpens(t *testing.T) {
	v := &stubVenue{avail: 1000, statusState: "INITIAL"}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	execID, err := Open(ctx, d, v, redeemSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	var state, ordID string
	var posN int
	if err := pool.QueryRow(ctx,
		`SELECT state, COALESCE(venue_ord_id,'') FROM fin_execution WHERE id=$1`, execID).
		Scan(&state, &ordID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_position WHERE execution_id=$1`, execID).Scan(&posN); err != nil {
		t.Fatal(err)
	}
	if state != "open" || ordID != "O1" || posN != 1 {
		t.Fatalf("INITIAL 应定 open+ordId+仓行: state=%s ord=%s pos=%d", state, ordID, posN)
	}
}
