package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

// O-41030 锚桩（BTC 挖矿对冲覆盖件——库存→目标空仓差驱动）：
// ①库存0.05无仓→卖单5张（ctVal0.01）+exec行；②库存变→目标同步；
// ③库存归零→买回 ReduceOnly 平光；④防御闸：ratio>1 配置拒动；
// ⑤库存账缺席/陈旧=零下单 fail-closed；⑥gap 告警：inv>0∧short=0
// 且调仓腿不在途→hedge_gap 行。

// hedgeStubVenue 桩 venue——Positions 返桩仓、PlaceOrder 录参、
// ResolveOrderDetail 恒 filled。
type hedgeStubVenue struct {
	pos      []okxexec.Position
	orders   []okxexec.OrderParams
	placeErr error
	posMode  string  // ""=net（桩缺省）；long_short_mode=双向户
	avail    float64 // ≤0=桩缺省充裕（1e9 保证金不缺）
	lever    float64 // ≤0=桩缺省 3x（实户档）
}

func (s *hedgeStubVenue) Positions(context.Context) ([]okxexec.Position, error) {
	return s.pos, nil
}
func (s *hedgeStubVenue) PlaceOrder(_ context.Context, p okxexec.OrderParams) (json.RawMessage, error) {
	s.orders = append(s.orders, p)
	return json.RawMessage(`{"code":"0"}`), s.placeErr
}
func (s *hedgeStubVenue) ResolveOrderDetail(context.Context, string, string) (okxexec.OrderState, float64, float64, float64, string, error) {
	return okxexec.StateFilled, 80000, 5, 0.1, "USDT", nil
}
func (s *hedgeStubVenue) AccountConfig(context.Context) (string, string, error) {
	return s.posMode, "3", nil
}
func (s *hedgeStubVenue) TradingAvailBal(context.Context, string) (float64, error) {
	if s.avail <= 0 {
		return 1e9, nil
	}
	return s.avail, nil
}
func (s *hedgeStubVenue) Leverage(context.Context, string, string, string) (float64, error) {
	if s.lever <= 0 {
		return 3, nil
	}
	return s.lever, nil
}

var hedgeTestMeta = hedgeMeta{ctVal: 0.01, lotSz: 1, minSz: 1} // BTC-USDT-SWAP 形：1张=0.01BTC

func hedgeFixture(t *testing.T) (*pgxpool.Pool, *config.Client) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	// 保证金前置摆渡读面：mark 价种行（md_ticks 主源——缺行=margin_fed_skip
	// 全锚失真，价取 stub 同档 80000）。
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),'okx','BTC-USDT-SWAP',80000)`); err != nil {
		t.Fatal(err)
	}
	return pool, cfg
}

func seedInventory(t *testing.T, pool *pgxpool.Pool, qty float64, ageH float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO ops_event
		(seat,event,ticket,note,sem,ts) VALUES('业主','量表','mined_inventory',$1,$2::jsonb,
		now()-make_interval(hours=>$3))`,
		"挖矿库存报账", `{"btc_qty":`+jsonNum(qty)+`}`, ageH); err != nil {
		t.Fatal(err)
	}
}

func jsonNum(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

func hedgeRows(t *testing.T, pool *pgxpool.Pool, ticket string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ops_event WHERE ticket=$1`, ticket).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestHedgeOpenFromZero(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	v := &hedgeStubVenue{}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 1 {
		t.Fatalf("下单数=%d 期望1", len(v.orders))
	}
	o := v.orders[0]
	if o.Side != "sell" || o.Sz != "5" || o.OrdType != "market" || o.TdMode != "cross" || o.ReduceOnly {
		t.Fatalf("订单形错: %+v", o)
	}
	if n := hedgeRows(t, pool, "hedge_exec"); n != 1 {
		t.Fatalf("exec 行数=%d 期望1", n)
	}
	// gap 告警让位——本拍调仓腿在途不算失灵
	if n := hedgeRows(t, pool, "hedge_gap"); n != 0 {
		t.Fatalf("调仓在途误报 gap %d 行", n)
	}
}

// 锚⑨ 双向户：posMode=long_short_mode→开仓腿 posSide=short 必带
// （生产实勘 51000 posSide error；long 行独立腿不阻对冲）。
func TestHedgeDualModePosSide(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	v := &hedgeStubVenue{posMode: "long_short_mode", pos: []okxexec.Position{
		{InstID: "BTC-USDT-SWAP", InstType: "SWAP", Pos: "10", PosSide: "long"}, // 手动多头独立腿——不阻空腿
	}}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 1 {
		t.Fatalf("下单数=%d 期望1（long 行不阻空腿）", len(v.orders))
	}
	o := v.orders[0]
	if o.Side != "sell" || o.PosSide != "short" || o.Sz != "5" {
		t.Fatalf("双向户开仓腿错: %+v", o)
	}
}

// 锚⑩ 双向户 short 行在持=对冲腿量计入（pos 恒正非负号——
// pos<0 判空=双向户漏算实勘）。
func TestHedgeDualShortCounted(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	v := &hedgeStubVenue{posMode: "long_short_mode", pos: []okxexec.Position{
		{InstID: "BTC-USDT-SWAP", InstType: "SWAP", Pos: "3", PosSide: "short"}, // 3张=0.03BTC空
	}}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 1 || v.orders[0].Side != "sell" || v.orders[0].Sz != "2" || v.orders[0].PosSide != "short" {
		t.Fatalf("双向户增量错: %+v", v.orders)
	}
}

func TestHedgeSyncOnInventoryChange(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	v := &hedgeStubVenue{pos: []okxexec.Position{
		{InstID: "BTC-USDT-SWAP", InstType: "SWAP", Pos: "-3"}, // 已有3张=0.03BTC空
	}}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 1 || v.orders[0].Side != "sell" || v.orders[0].Sz != "2" {
		t.Fatalf("增量空腿错: %+v", v.orders)
	}
}

func TestHedgeFlattenOnZero(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0, 0) // 库存归零→目标0→平光
	v := &hedgeStubVenue{pos: []okxexec.Position{
		{InstID: "BTC-USDT-SWAP", InstType: "SWAP", Pos: "-5"},
	}}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 1 || v.orders[0].Side != "buy" || !v.orders[0].ReduceOnly || v.orders[0].Sz != "5" {
		t.Fatalf("平光单错: %+v", v.orders)
	}
}

func TestHedgeRatioCapReject(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	if _, err := pool.Exec(ctx,
		`UPDATE app_config SET value='2.0' WHERE key='hedge.ratio'`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	v := &hedgeStubVenue{}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 0 {
		t.Fatalf("ratio>1 方向放大未拒：下了 %d 单", len(v.orders))
	}
}

func TestHedgeNoInventoryNoOrder(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	v := &hedgeStubVenue{}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 0 {
		t.Fatalf("无库存账下了 %d 单", len(v.orders))
	}
}

func TestHedgeStaleInventoryNoOrder(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 100) // 100h>72h 陈旧阈
	v := &hedgeStubVenue{}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 0 {
		t.Fatalf("陈旧库存账下了 %d 单", len(v.orders))
	}
}

func TestHedgeGapAlert(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.005, 0) // 0.005BTC→0.5张<minSz=1——腿跳不动
	v := &hedgeStubVenue{}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 0 {
		t.Fatalf("sub-minSz 下了 %d 单", len(v.orders))
	}
	if n := hedgeRows(t, pool, "hedge_gap"); n != 1 {
		t.Fatalf("覆盖缺口未告警 gap 行=%d 期望1", n)
	}
}

// 锚⑩ 保证金按需摆渡（坑处置 51008 insufficient margin 根修）：
// trading 可用不足 IM→redeem 缝按缺口补,摆渡后照下单;
// 赎回败=让位零单 margin_fed_skip 行在账。
func TestHedgeMarginFedRedeem(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0) // 5张=0.05BTC×80000=$4000名义,3x需IM$1333.33
	v := &hedgeStubVenue{avail: 500, lever: 3}
	var calls []float64
	redeem := func(_ context.Context, amt float64) error { calls = append(calls, amt); return nil }
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, redeem); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("摆渡调用=%d 期望1（缺口 4000/3-500=833.33）", len(calls))
	}
	if calls[0] < 800 || calls[0] > 900 {
		t.Fatalf("摆渡额=%.2f 期望≈833.33", calls[0])
	}
	if len(v.orders) != 1 {
		t.Fatalf("摆渡后未下单 orders=%d", len(v.orders))
	}
}

func TestHedgeMarginFedRedeemFail(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	v := &hedgeStubVenue{avail: 500, lever: 3}
	redeem := func(context.Context, float64) error { return fmt.Errorf("earn 余量不足") }
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, redeem); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 0 {
		t.Fatalf("赎回败仍下单 %d 单", len(v.orders))
	}
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event WHERE ticket='hedge_exec'
		ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil || !strings.Contains(note, "margin_fed_skip") {
		t.Fatalf("margin_fed_skip 行缺: note=%q err=%v", note, err)
	}
}

// 锚⑪ 保证金充裕=零摆渡（不白动 Earn——按需非盲摆）。
func TestHedgeMarginFedSufficientNoRedeem(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	v := &hedgeStubVenue{avail: 1e9, lever: 3}
	var calls []float64
	redeem := func(_ context.Context, amt float64) error { calls = append(calls, amt); return nil }
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, redeem); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Fatalf("保证金充裕仍摆渡 %d 次", len(calls))
	}
	if len(v.orders) != 1 {
		t.Fatalf("充裕未下单 orders=%d", len(v.orders))
	}
}

// 锚⑫ O-70310 业主指令闸：hedge.paused=true=调仓腿跳过（零下单），
// 覆盖缺口告警同抑（指令收紧=缺口本意非失灵），成本行照走。
func TestHedgePausedSkipsAdjust(t *testing.T) {
	pool, cfg := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.05, 0)
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value,updated_by) VALUES('hedge.paused','true','test')
		 ON CONFLICT (key) DO UPDATE SET value='true'::jsonb`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil { // 快照重载见 paused=true
		t.Fatal(err)
	}
	v := &hedgeStubVenue{}
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta, nil); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 0 {
		t.Fatalf("paused 仍下单 %d 单——指令闸失效", len(v.orders))
	}
	if n := hedgeRows(t, pool, "hedge_gap"); n != 0 {
		t.Fatalf("paused 误报 gap 告警 %d 行（指令收紧非失灵）", n)
	}
	if n := hedgeRows(t, pool, "hedge_exec"); n != 0 {
		t.Fatalf("paused 误写 exec 行 %d", n)
	}
}
