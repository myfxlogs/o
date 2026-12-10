package perfnav

import (
	"math/big"
	"strings"
	"testing"
	"time"
)

// collect_test.go —— B1 collector 腿装配面：现金/持仓腿映射
// scope/价源/leg_key/解析败跳过——venue 读件由调用侧注入，本件
// 纯装配逻辑回归。

func TestCollectCashLegsScopeAndPrice(t *testing.T) {
	ts := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	rows := []CashRow{
		{Venue: "okx", AccountID: "okx:trading", Ccy: "USDT", Qty: "1234.5", TS: ts},
		{Venue: "okx", AccountID: "okx:trading", Ccy: "BTC", Qty: "0.5", TS: ts},
		{Venue: "okx", AccountID: "okx:funding", Ccy: "ETH", Qty: "-0.001", TS: ts}, // 负残如实透传
		{Venue: "okx", AccountID: "okx:legacy", Ccy: "DOGE", Qty: "10", TS: ts},     // excluded scope
		{Venue: "okx", AccountID: "okx:unknown", Ccy: "XRP", Qty: "7", TS: ts},      // 未登记
		{Venue: "okx", AccountID: "okx:trading", Ccy: "BAD", Qty: "notanumber", TS: ts},
	}
	scope := func(acct string) ScopeView {
		switch acct {
		case "okx:trading", "okx:funding":
			return ScopeView{State: ScopeActive, Deployable: true, Registered: true}
		case "okx:legacy":
			return ScopeView{State: ScopeExcluded, Registered: true}
		}
		return ScopeView{}
	}
	px := func(venue, acct, asset string) (PriceQuote, bool) {
		if asset == "BTC" {
			return PriceQuote{Px: RatMust("90000"), Source: "okx_index_ticker:BTC-USDT", TS: ts}, true
		}
		return PriceQuote{}, false
	}
	legs, bad := CollectCashLegs(rows, scope, px)
	if len(legs) != 5 || len(bad) != 1 {
		t.Fatalf("legs=%d bad=%v want 5/1", len(legs), bad)
	}
	byKey := map[string]InputLeg{}
	for _, l := range legs {
		byKey[l.AccountID+"/"+l.Asset] = l
	}
	usdt := byKey["okx:trading/USDT"]
	if usdt.PriceUSD == nil || usdt.PriceUSD.Cmp(RatMust("1")) != 0 || usdt.PriceSource != "usd_par" {
		t.Fatalf("USDT 价锚错: %+v", usdt)
	}
	if usdt.LegKey != "cash:USDT" || usdt.ScopeState != ScopeActive || !usdt.ScopeDeployable {
		t.Fatalf("USDT 腿字段错: %+v", usdt)
	}
	btc := byKey["okx:trading/BTC"]
	if btc.PriceUSD == nil || btc.PriceUSD.Cmp(RatMust("90000")) != 0 || btc.PriceSource == "" {
		t.Fatalf("BTC 价解析错: %+v", btc)
	}
	eth := byKey["okx:funding/ETH"]
	if eth.AssetQty.Sign() >= 0 {
		t.Fatalf("ETH 负残未如实透传: %s", RatDecimal(eth.AssetQty, 8))
	}
	if eth.PriceUSD != nil {
		t.Fatal("ETH 无价源应 PriceUSD=nil（闸②会拒——collector 不自估）")
	}
	legacy := byKey["okx:legacy/DOGE"]
	if legacy.ScopeState != ScopeExcluded || legacy.ScopeDeployable {
		t.Fatalf("excluded 腿 deployable 不应真: %+v", legacy)
	}
	unk := byKey["okx:unknown/XRP"]
	if unk.ScopeState != ScopePending {
		t.Fatalf("未登记 scope 应 pending 列示: %+v", unk)
	}
	if bad[0] == "" {
		t.Fatal("坏 qty 应计 bad 供 MissingLeg")
	}
}

func TestCollectPositionLegs(t *testing.T) {
	ts := time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC)
	rows := []PositionRow{
		// SATS-USDT-SWAP 实案形：pos=399 合约 upl=0.159850572 USDT
		{Venue: "okx", AccountID: "okx:trading", InstID: "SATS-USDT-SWAP",
			PosID: "4167667404106887170", Pos: "399", PosSide: "short",
			SettleCcy: "USDT", Upl: "0.159850572", TS: ts},
		{Venue: "okx", AccountID: "okx:trading", InstID: "ETH-USDT-SWAP",
			Pos: "-2", PosSide: "net", SettleCcy: "USDT",
			Upl: "-0.004", TS: ts}, // 空头负 qty+负 upl——腿值恒=upl
		{Venue: "okx", AccountID: "okx:trading", InstID: "ZERO-USDT-SWAP",
			Pos: "0", PosSide: "net", SettleCcy: "USDT", Upl: "0", TS: ts}, // 零仓不产腿
		{Venue: "okx", AccountID: "okx:trading", InstID: "BAD-USDT-SWAP",
			Pos: "abc", PosSide: "net", SettleCcy: "USDT", Upl: "1", TS: ts},
		{Venue: "okx", AccountID: "okx:trading", InstID: "NOUPL-USDT-SWAP",
			Pos: "5", PosSide: "long", SettleCcy: "USDT", Upl: "", TS: ts}, // upl 缺席=bad
		{Venue: "okx", AccountID: "okx:trading", InstID: "BTCSET-USDT-SWAP",
			Pos: "1", PosSide: "long", SettleCcy: "BTC",
			Upl: "0.001", TS: ts}, // 非 peg 结算币→px 件折 USD
	}
	scope := func(string) ScopeView {
		return ScopeView{State: ScopeActive, Deployable: true, Registered: true}
	}
	px := func(venue, acct, asset string) (PriceQuote, bool) {
		if asset == "BTC" {
			return PriceQuote{Px: RatMust("90000"), Source: "okx_index:BTC-USD", TS: ts}, true
		}
		return PriceQuote{}, false
	}
	legs, bad := CollectPositionLegs(rows, scope, px)
	if len(legs) != 3 || len(bad) != 2 {
		t.Fatalf("legs=%d bad=%v want 3/2", len(legs), bad)
	}
	sats := legs[0]
	// B1 裁：qty=合约敞口语义；price=upl×ccyUSD/pos=每合约 MTM；
	// 腿值=qty×price=upl=0.159850572（USDT peg→USD 直等）。
	if sats.AssetQty.Cmp(RatMust("399")) != 0 {
		t.Fatalf("qty 应=合约数 399: %v", sats.AssetQty)
	}
	wantPx := new(big.Rat).SetFrac64(159850572, 1000000000)
	wantPx.Quo(wantPx, big.NewRat(399, 1))
	if sats.PriceUSD == nil || sats.PriceUSD.Cmp(wantPx) != 0 {
		t.Fatalf("price 应=upl/pos: %v want %v", sats.PriceUSD, wantPx)
	}
	if sats.LegKey != "pos:4167667404106887170" {
		t.Fatalf("leg_key=%s want posID 源生键", sats.LegKey)
	}
	if !strings.HasPrefix(sats.PriceSource, "venue_upl_mtm:") {
		t.Fatalf("价源标识错: %s", sats.PriceSource)
	}
	val := new(big.Rat).Mul(sats.AssetQty, sats.PriceUSD)
	if val.Cmp(RatMust("0.159850572")) != 0 {
		t.Fatalf("腿值应恒=upl: %v", val)
	}
	eth := legs[1]
	if eth.AssetQty.Cmp(RatMust("-2")) != 0 {
		t.Fatalf("空头负 qty 透传错: %v", eth.AssetQty)
	}
	if eth.LegKey != "pos:ETH-USDT-SWAP:net" { // posID 缺席回退 instId+side
		t.Fatalf("leg_key=%s", eth.LegKey)
	}
	ethVal := new(big.Rat).Mul(eth.AssetQty, eth.PriceUSD)
	if ethVal.Cmp(RatMust("-0.004")) != 0 {
		t.Fatalf("ETH 腿值应=upl -0.004: %v", ethVal)
	}
	btc := legs[2]
	// BTC 结算币：price=upl×90000/pos=0.001×90000=90 USD/合约；
	// 腿值=1×90=90=0.001 BTC×90000。
	if btc.PriceUSD == nil || btc.PriceUSD.Cmp(RatMust("90")) != 0 {
		t.Fatalf("BTC-settle 折价错: %v", btc.PriceUSD)
	}
}
