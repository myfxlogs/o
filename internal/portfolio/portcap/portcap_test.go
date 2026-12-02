// riskcap_test.go —— 组合风险帽纯函数测试（工单O-54610 验收锚③：
// 净方向敞口跨 venue 合并/流动性折扣/保证金聚合/超帽零动作/
// insufficient 路径——真跑零 skip）。
package portcap

import (
	"math"
	"testing"
)

func testTax() Taxonomy {
	return Taxonomy{
		Stable:    map[string]bool{"USDT": true, "USDC": true, "USD": true},
		BTC:       map[string]bool{"BTC": true, "WBTC": true},
		CFDVenues: map[string]bool{"cmc": true},
	}
}

func testCaps() Caps {
	return Caps{VenueMaxPct: 0.6, CoinMaxPct: 0.4, LockPremium: 0.5,
		MarginMaxU: 0.5, MinCorrObs: 3}
}

// TestCoinNetCrossVenueMerge 净方向敞口跨 venue 合并——同币种
// okx 多 + mt5 空相抵后净额对帽（spec 测试锚①）。
func TestCoinNetCrossVenueMerge(t *testing.T) {
	cells := []Cell{
		{Venue: "okx", Coin: "BTC", USD: 50000, NetUSD: 50000},
		{Venue: "mt5", Coin: "BTC", USD: 30000, NetUSD: -30000},
		{Venue: "okx", Coin: "ETH", USD: 10000, NetUSD: 10000},
	}
	r := Assess(cells, 100000, true, nil, nil, nil, testTax(), testCaps())
	var btc, eth *CoinRow
	for i := range r.Coin {
		switch r.Coin[i].Coin {
		case "BTC":
			btc = &r.Coin[i]
		case "ETH":
			eth = &r.Coin[i]
		}
	}
	if btc == nil || eth == nil {
		t.Fatalf("coin rows 缺 BTC/ETH: %+v", r.Coin)
	}
	if btc.NetUSD != 20000 {
		t.Fatalf("BTC 跨 venue 净额应=20000 实得 %v", btc.NetUSD)
	}
	if btc.Cluster != "btc" {
		t.Fatalf("BTC 簇应=btc 实得 %q", btc.Cluster)
	}
	if btc.Pct != 0.2 {
		t.Fatalf("BTC pct 应=0.2 实得 %v", btc.Pct)
	}
	if btc.Over {
		t.Fatal("BTC 20%<40%帽 不应超帽")
	}
	if eth.Pct != 0.1 || eth.Cluster != "coin_ETH" {
		t.Fatalf("ETH 读数错: %+v", *eth)
	}
}

// TestCoinLockPremium 流动性折扣——锁仓部分按 premium 加权计入
// 有效敞口（TRX 质押 14d unfreeze 案；spec 测试锚②）。
func TestCoinLockPremium(t *testing.T) {
	cells := []Cell{
		{Venue: "tron", Coin: "TRX", USD: 42000, NetUSD: 42000,
			LockedUSD: 42000, LockDays: 14},
	}
	r := Assess(cells, 120000, true, nil, nil, nil, testTax(), testCaps())
	var trx *CoinRow
	for i := range r.Coin {
		if r.Coin[i].Coin == "TRX" {
			trx = &r.Coin[i]
		}
	}
	if trx == nil {
		t.Fatal("TRX 行缺")
	}
	// eff=|42000|+42000×0.5=63000 → pct=0.525>0.4 超帽
	if math.Abs(trx.EffUSD-63000) > 1e-6 {
		t.Fatalf("TRX eff 应=63000 实得 %v", trx.EffUSD)
	}
	if !trx.Over {
		t.Fatal("TRX eff 52.5%>40%帽 应超帽（锁仓溢价口径）")
	}
	// premium=0 退化 |net| 口径——42/120=35%<40% 不超
	caps := testCaps()
	caps.LockPremium = 0
	r2 := Assess(cells, 120000, true, nil, nil, nil, testTax(), caps)
	for _, c := range r2.Coin {
		if c.Coin == "TRX" && (c.Over || math.Abs(c.EffUSD-42000) > 1e-6) {
			t.Fatalf("premium=0 应退化净额口径: %+v", c)
		}
	}
}

// TestMarginAggregation 保证金聚合——U=Σused/Σequity，stale 账户
// 剔除（spec 测试锚③）。
func TestMarginAggregation(t *testing.T) {
	accts := []MarginAcct{
		{Venue: "cmc", ID: "a1", EquityUSD: 60000, UsedUSD: 20000},
		{Venue: "cmc", ID: "a2", EquityUSD: 40000, UsedUSD: 10000},
		{Venue: "cmc", ID: "a3", EquityUSD: 50000, UsedUSD: 90000, Stale: true},
	}
	r := Assess(nil, 100000, true, accts, nil, nil, testTax(), testCaps())
	// U=(20000+10000)/(60000+40000)=0.3<0.5；stale 户剔除
	if math.Abs(r.Margin.U-0.3) > 1e-9 {
		t.Fatalf("U 应=0.3 实得 %v", r.Margin.U)
	}
	if r.Margin.NAcct != 2 || r.Margin.StaleN != 1 {
		t.Fatalf("账户计数错: %+v", r.Margin)
	}
	if r.Margin.Over {
		t.Fatal("U=0.3<0.5 不应超帽")
	}
	// 全 stale → U=NaN+margin insufficient
	r2 := Assess(nil, 100000, true,
		[]MarginAcct{{Venue: "cmc", EquityUSD: 1, UsedUSD: 1, Stale: true}},
		nil, nil, testTax(), testCaps())
	if !math.IsNaN(r2.Margin.U) {
		t.Fatalf("全 stale U 应 NaN 实得 %v", r2.Margin.U)
	}
	found := false
	for _, s := range r2.Insufficient {
		if s == "margin" {
			found = true
		}
	}
	if !found {
		t.Fatalf("全 stale 应标 margin insufficient: %v", r2.Insufficient)
	}
}

// TestOverCapZeroAction 超帽检测=记账位——Report.OverN 计数+
// Over 标志，零动作面（无 exec/alert 字段——shadow 纯度由类型
// 结构保证：Report 无任何动作方法，编译期禁线）。
func TestOverCapZeroAction(t *testing.T) {
	cells := []Cell{
		{Venue: "okx", Coin: "BTC", USD: 80000, NetUSD: 80000},
	}
	r := Assess(cells, 100000, true, nil, nil, nil, testTax(), testCaps())
	// venue 80%>60% 超帽 + coin 80%>40% 超帽 → OverN=2
	if r.OverN != 2 {
		t.Fatalf("OverN 应=2 实得 %d（venue+coin 双超）", r.OverN)
	}
	for _, v := range r.Venue {
		if v.Venue == "okx" && !v.Over {
			t.Fatal("okx venue 80%>60% 应 Over")
		}
	}
}

// TestCorrInsufficient 数据不足路径——重叠日数<MinCorrObs 标
// Enough=false 且 Rho=NaN 不编造系数（spec 测试锚④）。
func TestCorrInsufficient(t *testing.T) {
	series := map[string]map[string]float64{
		"bot1": {"d1": 0.01, "d2": -0.02, "d3": 0.03},
		"bot2": {"d1": 0.01, "d2": -0.02, "d3": 0.03},
		"bot3": {"d1": 0.01, "d2": -0.02}, // 仅 2 日重叠<3
	}
	cl := map[string]string{"bot1": "btc", "bot2": "btc", "bot3": "btc"}
	rows := corrRows(series, cl, testCaps())
	if len(rows) != 3 {
		t.Fatalf("3 组件应 3 对 实得 %d", len(rows))
	}
	for _, p := range rows {
		if p.B == "bot3" {
			if p.Enough || !math.IsNaN(p.Rho) {
				t.Fatalf("bot3 对样本不足应 Enough=false+Rho=NaN: %+v", p)
			}
			if p.N != 2 {
				t.Fatalf("bot3 对 N 应=2 实得 %d", p.N)
			}
		} else {
			if !p.Enough || math.Abs(p.Rho-1) > 1e-9 {
				t.Fatalf("bot1×bot2 同序列 rho 应=1: %+v", p)
			}
		}
	}
	// 全部不足→Assess 标 corr insufficient
	r := Assess(nil, 100000, true, nil, series, cl, testTax(), testCaps())
	// bot3 对不足但 bot1×bot2 够 → corrOK=1 不 insufficient
	found := false
	for _, s := range r.Insufficient {
		if s == "corr" {
			found = true
		}
	}
	if found {
		t.Fatal("存在够样本对不应标 corr insufficient")
	}
}

// TestNavFailClosed NAV 缺席→全维 insufficient 零读数（fail-closed）。
func TestNavFailClosed(t *testing.T) {
	r := Assess([]Cell{{Venue: "okx", Coin: "BTC", USD: 1, NetUSD: 1}},
		0, false, nil, nil, nil, testTax(), testCaps())
	if len(r.Venue) != 0 || len(r.Coin) != 0 || len(r.Corr) != 0 {
		t.Fatal("NAV 缺席应零维读数")
	}
	if len(r.Insufficient) == 0 || r.Insufficient[0] != "nav" {
		t.Fatalf("应标 nav insufficient: %v", r.Insufficient)
	}
}

// TestClusterTaxonomy 簇分类——CFD venue 优先→tradfi_cfd；BTC 系；
// 稳定币系；余各自 coin_ 簇（禁假聚合）。
func TestClusterTaxonomy(t *testing.T) {
	tax := testTax()
	cases := []struct{ coin, venue, want string }{
		{"X-AFQUL", "cmc", "tradfi_cfd"},
		{"BTC", "okx", "btc"},
		{"WBTC", "okx", "btc"},
		{"USDT", "okx", "stable"},
		{"TRX", "okx", "coin_TRX"},
		{"ETH", "mt5", "coin_ETH"},
	}
	for _, c := range cases {
		if got := tax.Cluster(c.coin, c.venue); got != c.want {
			t.Fatalf("Cluster(%s,%s)=%q 应=%q", c.coin, c.venue, got, c.want)
		}
	}
}

// TestUnmeasuredNet 方向不可测单元——NaN net 计 UnmeasUSD 不入
// 净额（网格库存偏置未测不虚构方向）。
func TestUnmeasuredNet(t *testing.T) {
	cells := []Cell{
		{Venue: "okx", Coin: "BTC", USD: 30000, NetUSD: math.NaN()}, // grid bot
		{Venue: "okx", Coin: "BTC", USD: 20000, NetUSD: 20000},      // 方向仓
	}
	r := Assess(cells, 100000, true, nil, nil, nil, testTax(), testCaps())
	for _, c := range r.Coin {
		if c.Coin == "BTC" {
			if c.NetUSD != 20000 {
				t.Fatalf("NaN net 不应入净额: net=%v", c.NetUSD)
			}
			if c.UnmeasUSD != 30000 {
				t.Fatalf("不可测部分应=30000 实得 %v", c.UnmeasUSD)
			}
		}
	}
}
