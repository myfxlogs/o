package perfnav

import (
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
		{Venue: "okx", AccountID: "okx:trading", InstID: "BTC-USDT-SWAP",
			InstType: "SWAP", Pos: "0.5", PosSide: "long", Ccy: "BTC",
			MarkPx: "89500.5", TS: ts},
		{Venue: "okx", AccountID: "okx:trading", InstID: "ETH-USDT-SWAP",
			InstType: "SWAP", Pos: "-2", PosSide: "net", Ccy: "ETH",
			MarkPx: "", TS: ts}, // 空 markPx→px 件兜底
		{Venue: "okx", AccountID: "okx:trading", InstID: "ZERO-USDT-SWAP",
			InstType: "SWAP", Pos: "0", PosSide: "net", TS: ts}, // 零仓不产腿
		{Venue: "okx", AccountID: "okx:trading", InstID: "BAD-USDT-SWAP",
			InstType: "SWAP", Pos: "abc", PosSide: "net", TS: ts},
	}
	scope := func(string) ScopeView {
		return ScopeView{State: ScopeActive, Deployable: true, Registered: true}
	}
	px := func(venue, acct, asset string) (PriceQuote, bool) {
		if asset == "ETH-USDT-SWAP" {
			return PriceQuote{Px: RatMust("3500"), Source: "okx_index_ticker:ETH-USDT", TS: ts}, true
		}
		return PriceQuote{}, false
	}
	legs, bad := CollectPositionLegs(rows, scope, px)
	if len(legs) != 2 || len(bad) != 1 {
		t.Fatalf("legs=%d bad=%v want 2/1", len(legs), bad)
	}
	btc := legs[0]
	if btc.AssetQty.Cmp(RatMust("0.5")) != 0 || btc.PriceUSD.Cmp(RatMust("89500.5")) != 0 {
		t.Fatalf("BTC 腿错: %+v", btc)
	}
	if btc.LegKey != "pos:BTC-USDT-SWAP:long" {
		t.Fatalf("leg_key=%s want pos:BTC-USDT-SWAP:long", btc.LegKey)
	}
	if !strings.HasPrefix(btc.PriceSource, "venue_mark_px:") {
		t.Fatalf("markPx 价源标识错: %s", btc.PriceSource)
	}
	eth := legs[1]
	if eth.AssetQty.Sign() >= 0 {
		t.Fatal("空头 pos=-2 应负 qty 透传")
	}
	if eth.PriceUSD == nil || eth.PriceUSD.Cmp(RatMust("3500")) != 0 {
		t.Fatalf("ETH markPx 空应走 px 件: %+v", eth)
	}
}
