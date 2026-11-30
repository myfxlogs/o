package main

import (
	"context"
	"encoding/json"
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
	posMode  string // ""=net（桩缺省）；long_short_mode=双向户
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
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
	if err := hedgeOnce(ctx, pool, cfg, v, "BTC-USDT-SWAP", hedgeTestMeta); err != nil {
		t.Fatal(err)
	}
	if len(v.orders) != 0 {
		t.Fatalf("sub-minSz 下了 %d 单", len(v.orders))
	}
	if n := hedgeRows(t, pool, "hedge_gap"); n != 1 {
		t.Fatalf("覆盖缺口未告警 gap 行=%d 期望1", n)
	}
}
