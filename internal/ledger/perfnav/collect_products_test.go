package perfnav

import (
	"testing"
	"time"
)

// collect_products_test.go —— DCD/Earn/MT5 产品腿装配面回归：
// 腿键形/估值模型/置信度/state 过滤/解析败跳过。

func TestCollectDcdLegs(t *testing.T) {
	ts := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	rows := []DcdRow{
		{Venue: "okx", AccountID: "okx:dcd", OrdID: "11856539", State: "LIVE",
			NotionalCcy: "USDT", NotionalSz: "450", TS: ts},
		{Venue: "okx", AccountID: "okx:dcd", OrdID: "11448262", State: "live",
			NotionalCcy: "BTC", NotionalSz: "0.0207", TS: ts},
		{Venue: "okx", AccountID: "okx:dcd", OrdID: "11856589", State: "SETTLED",
			NotionalCcy: "USDT", NotionalSz: "450", TS: ts}, // 结算=现金链承接不产腿
		{Venue: "okx", AccountID: "okx:dcd", OrdID: "9", State: "pending_settle",
			NotionalCcy: "USDT", NotionalSz: "10", TS: ts}, // 间隙态仍产腿防闪断
		{Venue: "okx", AccountID: "okx:dcd", OrdID: "bad", State: "live",
			NotionalCcy: "USDT", NotionalSz: "NaN", TS: ts},
	}
	scope := func(acct string) ScopeView {
		return ScopeView{State: ScopeActive, Deployable: true, Registered: true}
	}
	px := func(venue, acct, asset string) (PriceQuote, bool) {
		if asset == "BTC" {
			return PriceQuote{Px: RatMust("90000"), Source: "okx_index:BTC-USD", TS: ts}, true
		}
		return PriceQuote{}, false
	}
	legs, bad := CollectDcdLegs(rows, scope, px)
	if len(legs) != 3 || len(bad) != 1 {
		t.Fatalf("legs=%d bad=%v want 3/1", len(legs), bad)
	}
	l0 := legs[0]
	if l0.LegKey != "dcd:11856539" || l0.Asset != "USDT" ||
		l0.ValuationModel != ValNotionalShadow || l0.Confidence != ConfLow ||
		l0.NetRole != "" || l0.PriceUSD == nil || l0.PriceUSD.Cmp(RatMust("1")) != 0 {
		t.Fatalf("leg0=%+v", l0)
	}
	l1 := legs[1]
	if l1.Asset != "BTC" || l1.PriceUSD == nil || l1.PriceUSD.Cmp(RatMust("90000")) != 0 {
		t.Fatalf("leg1 price=%v", l1.PriceUSD)
	}
	if legs[2].LegKey != "dcd:9" { // pending_settle 腿在册
		t.Fatalf("leg2=%+v", legs[2])
	}
	// 未登记账户→pending 列示不计
	legs2, _ := CollectDcdLegs(rows[:1], nil, nil)
	if legs2[0].ScopeState != ScopePending || legs2[0].ScopeDeployable {
		t.Fatalf("unregistered scope=%+v", legs2[0])
	}
}

func TestCollectEarnLegs(t *testing.T) {
	ts := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	rows := []EarnRow{
		{Venue: "okx", AccountID: "okx:earn", Ccy: "USDT", Amt: "7796.8851284", TS: ts},
		{Venue: "okx", AccountID: "okx:earn", Ccy: "ETH", Amt: "0.00000001", TS: ts},
		{Venue: "okx", AccountID: "okx:earn", Ccy: "DOGE", Amt: "oops", TS: ts},
	}
	scope := func(acct string) ScopeView {
		return ScopeView{State: ScopeActive, Deployable: true, Registered: true}
	}
	legs, bad := CollectEarnLegs(rows, scope, nil)
	if len(legs) != 2 || len(bad) != 1 {
		t.Fatalf("legs=%d bad=%v want 2/1", len(legs), bad)
	}
	l0 := legs[0]
	if l0.LegKey != "earn_bal:USDT" || l0.Asset != "USDT" ||
		l0.ValuationModel != ValSpotMark || l0.Confidence != ConfHigh ||
		l0.SourceType != SrcVenueAPI {
		t.Fatalf("leg0=%+v", l0)
	}
	if l0.AssetQty == nil || l0.AssetQty.Cmp(RatMust("7796.8851284")) != 0 {
		t.Fatalf("qty=%v", l0.AssetQty)
	}
}

func TestCollectMt5Legs(t *testing.T) {
	ts := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	rows := []Mt5EquityRow{
		{Venue: "xmglobal", AccountID: "xmglobal:110660304", EquityUSD: "12345.67", TS: ts},
		{Venue: "xmglobal", AccountID: "xmglobal:110660304", EquityUSD: "bad", TS: ts},
	}
	scope := func(acct string) ScopeView {
		return ScopeView{State: ScopeActive, Deployable: true, Registered: true}
	}
	legs, bad := CollectMt5Legs(rows, scope)
	if len(legs) != 1 || len(bad) != 1 {
		t.Fatalf("legs=%d bad=%v want 1/1", len(legs), bad)
	}
	l := legs[0]
	if l.LegKey != "mt5eq:xmglobal:110660304" || l.Asset != "USD" ||
		l.ValuationModel != ValVenueEq || l.Confidence != ConfHigh ||
		l.PriceUSD == nil || l.PriceUSD.Cmp(RatMust("1")) != 0 {
		t.Fatalf("leg=%+v", l)
	}
}
