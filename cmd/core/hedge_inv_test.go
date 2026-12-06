package main

// hedge_inv_test.go —— O-50409 锚桩（挖矿库存自动推导件）：验收①
// 现货0.003+活期0.002+应付0.001→btc_qty=0.004；②同值重跑零新行/
// 差0.0002 出土；③venue 读败零行不写0谎报；④DCI 在持BTC档不入
// 对冲基数（call封顶双押钉——SETTLED·USDT·REFUND 同不入）；
// ⑤心跳兜底 12h 补行。

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/trading/binanceexec"
)

// hedgeStubBinance 桩 binance 只读面——三读独立注败（读败=不写行
// 验收③须能单源断）。
type hedgeStubBinance struct {
	spot       map[string]float64
	earn       []binanceexec.EarnPositionRow
	dci        []binanceexec.DCIPosition
	accountErr error
	earnErr    error
	dciErr     error
}

func (s *hedgeStubBinance) Account(context.Context) (map[string]float64, error) {
	return s.spot, s.accountErr
}
func (s *hedgeStubBinance) EarnFlexiblePosition(context.Context, string) ([]binanceexec.EarnPositionRow, error) {
	return s.earn, s.earnErr
}
func (s *hedgeStubBinance) DCIPositions(context.Context) ([]binanceexec.DCIPosition, error) {
	return s.dci, s.dciErr
}

// dciPosRow 夹具——flexNum unexported 经 JSON 反解双态面进（同
// binance_dci_test dciProduct 径）。
func dciPosRow(t *testing.T, status, investCoin string, amt float64) binanceexec.DCIPosition {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{
		"id": "1", "investCoin": investCoin, "exercisedCoin": "USDT",
		"subscriptionAmount": amt, "purchaseStatus": status,
		"optionType": "CALL", "strikePrice": "90000", "duration": 1,
	})
	var p binanceexec.DCIPosition
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// earnRow 夹具——EarnPosition.TotalAmount=flexNum 同经 JSON 进。
func earnRow(t *testing.T, asset string, amt float64) binanceexec.EarnPositionRow {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"asset": asset, "totalAmount": amt})
	var p binanceexec.EarnPositionRow
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// seedPayable 应付台账夹具（accrue=+额——PartnerPayable=SUM(amount)）。
func seedPayable(t *testing.T, pool *pgxpool.Pool, venue, ccy string, amt float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO fin_partner_payable
		(venue,ccy,kind,amount,ref,occurred_at) VALUES($1,$2,'accrue',$3,$4,now())`,
		venue, ccy, amt, "t-"+time.Now().Format("150405.000")); err != nil {
		t.Fatal(err)
	}
}

// invQty 最新库存行 btc_qty 读回（验收断言面——sem->>'btc_qty' 主读同
// hedgeInventory 径）。
func invQty(t *testing.T, pool *pgxpool.Pool) (float64, bool) {
	t.Helper()
	qty, _, found, err := hedgeInventory(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}
	return qty, found
}

// 验收①：现货0.003+活期0.002+DCI0+应付0.001→btc_qty=0.004。
func TestDeriveInventoryAnchor(t *testing.T) {
	pool, _ := hedgeFixture(t)
	ctx := context.Background()
	seedPayable(t, pool, "binance", "BTC", 0.001)
	src := &hedgeStubBinance{
		spot: map[string]float64{"BTC": 0.003},
		earn: []binanceexec.EarnPositionRow{earnRow(t, "BTC", 0.002)},
	}
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	qty, found := invQty(t, pool)
	if !found || qty < 0.004-1e-9 || qty > 0.004+1e-9 {
		t.Fatalf("库存推导锚: 期望0.004 got=%v found=%v", qty, found)
	}
	// 验收②a：同值重跑→零新行（差<eps∧龄<心跳）。
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	if n := hedgeRows(t, pool, "mined_inventory"); n != 1 {
		t.Fatalf("同值重跑应零新行: mined_inventory=%d", n)
	}
	// 验收②b：活期+0.0002→差阈外→新行出土。
	src.earn = []binanceexec.EarnPositionRow{earnRow(t, "BTC", 0.0022)}
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	if n := hedgeRows(t, pool, "mined_inventory"); n != 2 {
		t.Fatalf("差0.0002应出土新行: mined_inventory=%d", n)
	}
	qty, _ = invQty(t, pool)
	if qty < 0.0042-1e-9 || qty > 0.0042+1e-9 {
		t.Fatalf("新行 qty 应=0.0042: %v", qty)
	}
	// O-70240：环比上行≥eps=入账事件——mining_infeed 独立 ticket 落账。
	if n := hedgeRows(t, pool, "mining_infeed"); n != 1 {
		t.Fatalf("入账上行应落 mining_infeed 一行: %d", n)
	}
}

// 验收③：venue 读败→零行（不写0谎报——三读源逐一断验）。
func TestDeriveInventoryReadFailNoRow(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  *hedgeStubBinance
	}{
		{"account", &hedgeStubBinance{accountErr: errors.New("boom")}},
		{"earn", &hedgeStubBinance{
			spot: map[string]float64{"BTC": 0.003}, earnErr: errors.New("boom")}},
		{"dci", &hedgeStubBinance{
			spot: map[string]float64{"BTC": 0.003}, dciErr: errors.New("boom")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, _ := hedgeFixture(t)
			err := deriveInventory(context.Background(), pool, tc.src)
			if err == nil {
				t.Fatal("读败应上抛 err")
			}
			if n := hedgeRows(t, pool, "mined_inventory"); n != 0 {
				t.Fatalf("读败写了 %d 行（谎报零库存嫌疑）", n)
			}
		})
	}
}

// 验收④：DCI 在持BTC档本金不入对冲基数（已带call封顶——业主裁
// 2026-11-30 拆开走）；SETTLED/USDT档/REFUND 同不入。读仍走（note 显形）。
func TestDeriveInventoryDCIFilter(t *testing.T) {
	pool, _ := hedgeFixture(t)
	ctx := context.Background()
	src := &hedgeStubBinance{
		spot: map[string]float64{"BTC": 0.001},
		dci: []binanceexec.DCIPosition{
			dciPosRow(t, "PENDING", "BTC", 0.001),           // 在持BTC档→不入基数
			dciPosRow(t, "SETTLED", "BTC", 0.005),           // 已结算→不入
			dciPosRow(t, "PURCHASE_SUCCESS", "USDT", 0.002), // USDT档→不入
			dciPosRow(t, "REFUNDING", "BTC", 0.003),         // 退款链→不入
		},
	}
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	qty, found := invQty(t, pool)
	// 期望=现货0.001——DCI 全档不入对冲基数（应付零——未 seed）。
	if !found || qty < 0.001-1e-9 || qty > 0.001+1e-9 {
		t.Fatalf("DCI 剔除锚: 期望0.001 got=%v found=%v", qty, found)
	}
}

// 验收⑤：心跳兜底——上行>12h 同值仍补行（陈旧闸 72h 余量内）。
func TestDeriveInventoryHeartbeat(t *testing.T) {
	pool, _ := hedgeFixture(t)
	ctx := context.Background()
	seedInventory(t, pool, 0.003, 13) // 13h 前手工行同值域
	src := &hedgeStubBinance{
		spot: map[string]float64{"BTC": 0.003},
		earn: []binanceexec.EarnPositionRow{earnRow(t, "BTC", 0.0)},
	}
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	// 差=0<eps 但龄13h>12h→心跳补行。
	if n := hedgeRows(t, pool, "mined_inventory"); n != 2 {
		t.Fatalf("心跳应补行: mined_inventory=%d 期望2", n)
	}
}

// O-70240 入账感知三态：上行→mining_infeed 行；下行/同值→零行；
// 首行（found=false 基线建立）→零行（非入账事件）。
func TestDeriveInventoryInfeed(t *testing.T) {
	pool, _ := hedgeFixture(t)
	ctx := context.Background()
	src := &hedgeStubBinance{
		spot: map[string]float64{"BTC": 0.010},
		earn: []binanceexec.EarnPositionRow{earnRow(t, "BTC", 0.0)},
	}
	// 首行=基线建立——非入账事件零 infeed 行。
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	if n := hedgeRows(t, pool, "mining_infeed"); n != 0 {
		t.Fatalf("首行基线不应落 infeed: %d", n)
	}
	// 下行（现货减半→库存降）→零 infeed。
	src.spot = map[string]float64{"BTC": 0.005}
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	if n := hedgeRows(t, pool, "mining_infeed"); n != 0 {
		t.Fatalf("下行不应落 infeed: %d", n)
	}
	// 上行回补（+0.005≥eps）→infeed 一行，note 载新旧值。
	src.spot = map[string]float64{"BTC": 0.010}
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	if n := hedgeRows(t, pool, "mining_infeed"); n != 1 {
		t.Fatalf("上行应落 infeed 一行: %d", n)
	}
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='mining_infeed' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0.005000", "0.010000", "+0.005000"} {
		if !strings.Contains(note, want) {
			t.Fatalf("infeed note 应载新旧值与差量（缺 %q）: %s", want, note)
		}
	}
}

// 边界：算后为零=写真值0行（应付超额钳零——非读败不拦）。
func TestDeriveInventoryZeroWrites(t *testing.T) {
	pool, _ := hedgeFixture(t)
	ctx := context.Background()
	seedPayable(t, pool, "binance", "BTC", 0.01)
	src := &hedgeStubBinance{spot: map[string]float64{"BTC": 0.003}}
	if err := deriveInventory(ctx, pool, src); err != nil {
		t.Fatal(err)
	}
	qty, found := invQty(t, pool)
	if !found || qty != 0 {
		t.Fatalf("超额占用应写真值0: qty=%v found=%v", qty, found)
	}
}
