// binance_dci_test.go —— O-49818 装配件桩测：avail 对抗锚（spec 钦定
// 0.1−0.067=0.033）+DCI 方言投影归一+对清单缺省回落。
package main

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"o/internal/platform/config"
	"o/internal/trading/binanceexec"
)

// 对抗锚：全额 0.1 − 应付 0.067 = 业主可动 0.033（spec 验收钉死值）。
func TestBinanceAvailAnchor(t *testing.T) {
	if got := binanceAvail(0.1, 0.067); math.Abs(got-0.033) > 1e-9 {
		t.Fatalf("avail 对抗锚: 0.1-0.067=0.033, got %v", got)
	}
	// 负应付钳 0（超付方向不放大 owner share——cmd/core money_card 先例）。
	if got := binanceAvail(0.1, -0.05); math.Abs(got-0.1) > 1e-9 {
		t.Fatalf("负应付应钳 0: got %v", got)
	}
	// 超额占用=零可动不负值（availOf 缺币语义=0 非负判据缺位）。
	if got := binanceAvail(0.05, 0.067); got != 0 {
		t.Fatalf("超额占用应钳 0: got %v", got)
	}
	if got := binanceAvail(0.0, 0.0); got != 0 {
		t.Fatalf("零余额零应付=0: got %v", got)
	}
}

// dciProduct 夹具——JSON 反解建（flexNum unexported 只能经 UnmarshalJSON
// 双态面进；顺带钉死 venue 字符串数字方言）。
func dciProduct(t *testing.T, mut func(map[string]any)) binanceexec.DCIProduct {
	t.Helper()
	m := map[string]any{
		"id": "2763978", "investCoin": "BTC", "exercisedCoin": "USDT",
		"optionType": "CALL", "strikePrice": "98000.5", "duration": 7,
		"settleDate": 1767225600000, "purchaseEndTime": 1766908800000,
		"apr": "12.3456", "minAmount": "0.001", "maxAmount": "5",
		"canPurchase": true,
	}
	if mut != nil {
		mut(m)
	}
	raw, _ := json.Marshal(m)
	var p binanceexec.DCIProduct
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// DCIProductList 方言投影：string id/apr 百分数/bool canPurchase/双向
// CALL→C PUT→P/expiry=settleDate 兜底 purchaseEndTime。
func TestDCIProductToDCD(t *testing.T) {
	p, ok := dciProductToDCD(dciProduct(t, nil), "BTC-USDT", "USDT")
	if !ok {
		t.Fatal("canPurchase=true 应入评估宇宙")
	}
	if p.ProductID != "bnd-dci-2763978" {
		t.Fatalf("inst 命名空间前缀错: %s", p.ProductID)
	}
	if p.Direction != "C" || p.Uly != "BTC-USDT" || p.QuoteCcy != "USDT" {
		t.Fatalf("方向/对归一错: %+v", p)
	}
	if math.Abs(p.AnnualizedYield-0.123456) > 1e-9 {
		t.Fatalf("apr 百分数→小数错: %v", p.AnnualizedYield)
	}
	if math.Abs(p.Strike-98000.5) > 1e-6 || math.Abs(p.MinSize-0.001) > 1e-9 {
		t.Fatalf("strike/minsize 投影错: %+v", p)
	}
	want := time.UnixMilli(1767225600000).UTC()
	if !p.Expiry.Equal(want) {
		t.Fatalf("expiry 应 settleDate: %v want %v", p.Expiry, want)
	}
	// PUT→P；settleDate 缺=purchaseEndTime 兜底。
	p2, ok := dciProductToDCD(dciProduct(t, func(m map[string]any) {
		m["optionType"] = "PUT"
		m["settleDate"] = 0
	}), "BTC-USDT", "USDT")
	if !ok || p2.Direction != "P" {
		t.Fatalf("PUT 应映 P: %+v ok=%v", p2, ok)
	}
	if !p2.Expiry.Equal(time.UnixMilli(1766908800000).UTC()) {
		t.Fatalf("expiry 兜底 purchaseEndTime 错: %v", p2.Expiry)
	}
	// canPurchase=false=不可申购不入宇宙；未知 optionType 弃。
	if _, ok := dciProductToDCD(dciProduct(t, func(m map[string]any) {
		m["canPurchase"] = false
	}), "BTC-USDT", "USDT"); ok {
		t.Fatal("canPurchase=false 应滤出")
	}
	if _, ok := dciProductToDCD(dciProduct(t, func(m map[string]any) {
		m["optionType"] = "STRADDLE"
	}), "BTC-USDT", "USDT"); ok {
		t.Fatal("未知 optionType 应弃")
	}
}

// O-50409 验收⑤锚：活期并入可动——现货0+活期0.002→可动0.002；
// 应付对合并额扣一次不逐桶重复扣（排雷钉）。
func TestBinanceAvailMergeEarn(t *testing.T) {
	out := binanceAvailMerge(
		map[string]float64{"BTC": 0},
		map[string]float64{"BTC": 0.002},
		map[string]float64{})
	if math.Abs(out["BTC"]-0.002) > 1e-9 {
		t.Fatalf("活期并入锚: 期望0.002 got=%v", out["BTC"])
	}
	// 合并后对一笔应付扣一次：现货0.003+活期0.002−应付0.001=0.004
	// （逐桶扣=0.003−0.001+0.002−0.001=0.003 双扣幻影——钉死不发生）。
	out = binanceAvailMerge(
		map[string]float64{"BTC": 0.003},
		map[string]float64{"BTC": 0.002},
		map[string]float64{"BTC": 0.001})
	if math.Abs(out["BTC"]-0.004) > 1e-9 {
		t.Fatalf("合并扣应付锚: 期望0.004 got=%v", out["BTC"])
	}
	// earn-only 币种入图（现货零余额币不丢活期面）。
	out = binanceAvailMerge(
		map[string]float64{},
		map[string]float64{"ETH": 0.5},
		map[string]float64{})
	if math.Abs(out["ETH"]-0.5) > 1e-9 {
		t.Fatalf("earn-only 币种锚: got=%v", out)
	}
}

// 对清单缺省回落 BTC-USDT（无池 config=键缺席路径）。
func TestBinanceDCIPairsDefault(t *testing.T) {
	pairs := binanceDCIPairs(config.New(nil))
	if len(pairs) != 1 || pairs[0] != "BTC-USDT" {
		t.Fatalf("缺省对清单应回落 BTC-USDT: %v", pairs)
	}
}
