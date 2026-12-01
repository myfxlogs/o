// yieldarm_test.go —— O-49274 锚测：报价解析/双条件放行律/报价排序面
// 三件（spec 钦定锚——纯函数面零 DB）。
package dcd

import (
	"testing"
	"time"
)

// TestParseProductsAnchor 报价解析锚：venue 方言包络（data.products
// 对象包络+数字字符串字段）→Product 字段归一。
func TestParseProductsAnchor(t *testing.T) {
	raw := []byte(`{"products":[
		{"productId":"BTC-USDT-261201-115000-C","uly":"BTC-USD",
		 "quoteCcy":"USDT","optType":"C","strike":"115000",
		 "expTime":"1798761600000","annualizedYield":"0.185",
		 "minSize":"0.0001","maxSize":"10"},
		{"productId":"BTC-USDT-261201-85000-P","uly":"BTC-USD",
		 "quoteCcy":"USDT","optType":"P","strike":"85000",
		 "expTime":"1798761600000","annualizedYield":"0.12",
		 "minSize":"100","maxSize":"100000"},
		{"productId":"bad","optType":"X"}
	]}`)
	ps, err := ParseProducts(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 {
		t.Fatalf("products=%d want 2（坏行弃）", len(ps))
	}
	c := ps[0]
	if c.Direction != "C" || c.Strike != 115000 || c.AnnualizedYield != 0.185 ||
		c.QuoteCcy != "USDT" || c.Expiry.IsZero() {
		t.Fatalf("C 行解析错: %+v", c)
	}
	if ps[1].Direction != "P" || ps[1].Strike != 85000 {
		t.Fatalf("P 行解析错: %+v", ps[1])
	}
}

// yieldFixture 双条件律判据常量（earn_apy=0.0176→阈=0.0528）。
var (
	ypTest  = YieldParams{AnchorMult: 1.15, APRMul: 3}
	npTest  = Params{NotionalPct: 50}
	yTestAP = 0.0176
	d7      = time.Now().UTC().Add(7 * 24 * time.Hour)
)

// TestDualConditionLaw 双条件放行律锚：95000-C 式深虚值薄息拒+近档
// 过阈提案+C/P 方向对称+机械闸随行。
func TestDualConditionLaw(t *testing.T) {
	spot := 100000.0
	cases := []struct {
		name    string
		p       Product
		avail   float64
		earnAPY float64
		wantV   string
		wantWhy string
	}{
		{"C近档过阈", Product{ProductID: "c1", Uly: "BTC-USD", Direction: "C",
			Strike: 118000, Expiry: d7, AnnualizedYield: 0.20, MinSize: 0.001},
			1.0, yTestAP, "proposed", ""},
		{"C锚下拒", Product{ProductID: "c2", Uly: "BTC-USD", Direction: "C",
			Strike: 110000, Expiry: d7, AnnualizedYield: 0.30, MinSize: 0.001},
			1.0, yTestAP, "rejected", "anchor_below"}, // 110000<115000 锚下——高息不救
		{"95000-C薄息拒", Product{ProductID: "c3", Uly: "BTC-USD", Direction: "C",
			Strike: 95000, Expiry: d7, AnnualizedYield: 0.20, MinSize: 0.001},
			1.0, yTestAP, "rejected", "anchor_below"}, // 深虚值 strike<spot 锚下先触
		{"C深虚值高息过锚拒息", Product{ProductID: "c4", Uly: "BTC-USD", Direction: "C",
			Strike: 140000, Expiry: d7, AnnualizedYield: 0.04, MinSize: 0.001},
			1.0, yTestAP, "rejected", "apr_below_3x_earn"}, // 锚上过但息率 4%<5.28% 薄息拒
		{"P折扣档过阈", Product{ProductID: "p1", Uly: "BTC-USD", QuoteCcy: "USDT",
			Direction: "P", Strike: 86000, Expiry: d7, AnnualizedYield: 0.15,
			MinSize: 100},
			10000, yTestAP, "proposed", ""}, // 86000≤87000(spot/1.15) 折扣买价律过
		{"P锚上拒", Product{ProductID: "p2", Uly: "BTC-USD", QuoteCcy: "USDT",
			Direction: "P", Strike: 90000, Expiry: d7, AnnualizedYield: 0.15,
			MinSize: 100},
			10000, yTestAP, "rejected", "anchor_above"},
		{"earn缺席unevaluable", Product{ProductID: "c5", Uly: "BTC-USD", Direction: "C",
			Strike: 118000, Expiry: d7, AnnualizedYield: 0.20, MinSize: 0.001},
			1.0, 0, "unevaluable", "earn_rate_absent"},
		{"名义不足机械闸", Product{ProductID: "c6", Uly: "BTC-USD", Direction: "C",
			Strike: 118000, Expiry: d7, AnnualizedYield: 0.20, MinSize: 0.5},
			0.5, yTestAP, "rejected", "notional_cap_below_min"}, // 0.5×50%<0.5
		{"avail缺位unevaluable", Product{ProductID: "c7", Uly: "BTC-USD", Direction: "C",
			Strike: 118000, Expiry: d7, AnnualizedYield: 0.20, MinSize: 0.001},
			-1, yTestAP, "unevaluable", "coins_absent"},
	}
	for _, c := range cases {
		e := EvaluateYield(c.p, spot, c.avail, c.earnAPY, ypTest, npTest)
		if e.Verdict != c.wantV || e.Reason != c.wantWhy {
			t.Errorf("%s: verdict=%s reason=%s want %s/%s",
				c.name, e.Verdict, e.Reason, c.wantV, c.wantWhy)
		}
		if e.Verdict == "proposed" && e.Template == "" {
			t.Errorf("%s: proposed 但 template 空", c.name)
		}
	}
	// 锚价覆盖律：业主报锚 120000→C strike 118000 拒（锚下）/125000 过。
	ypA := YieldParams{AnchorMult: 1.15, APRMul: 3, AnchorPx: 120000}
	e := EvaluateYield(Product{ProductID: "c8", Uly: "BTC-USD", Direction: "C",
		Strike: 118000, Expiry: d7, AnnualizedYield: 0.20, MinSize: 0.001},
		spot, 1.0, yTestAP, ypA, npTest)
	if e.Verdict != "rejected" || e.Reason != "anchor_below" {
		t.Fatalf("业主锚覆盖律失败: %s/%s", e.Verdict, e.Reason)
	}
	e = EvaluateYield(Product{ProductID: "c9", Uly: "BTC-USD", Direction: "C",
		Strike: 125000, Expiry: d7, AnnualizedYield: 0.20, MinSize: 0.001},
		spot, 1.0, yTestAP, ypA, npTest)
	if e.Verdict != "proposed" {
		t.Fatalf("业主锚上产品应过: %s/%s", e.Verdict, e.Reason)
	}
	// 双层锚浮动带律（业主令11-30）：px=82000底价+市涨 spot×mult
	// 上浮至103500——strike 100000 高于底价但低于浮带=拒（陈锚低价
	// 卖飞防）；旧语义（px覆盖）此例必过=对抗锚。
	ypF := YieldParams{AnchorMult: 1.15, APRMul: 3, AnchorPx: 82000}
	e = EvaluateYield(Product{ProductID: "c10", Uly: "BTC-USD", Direction: "C",
		Strike: 100000, Expiry: d7, AnnualizedYield: 0.30, MinSize: 0.001},
		90000, 1.0, yTestAP, ypF, npTest)
	if e.Verdict != "rejected" || e.Reason != "anchor_below" {
		t.Fatalf("浮动带律失败(应拒陈锚下卖飞): %s/%s", e.Verdict, e.Reason)
	}
	// 同参市崩径：spot 50000→max(82000,57500)=82000 底价锚不跟跌——
	// 82000 以下全拒=持币等（绝价地板律）。
	e = EvaluateYield(Product{ProductID: "c11", Uly: "BTC-USD", Direction: "C",
		Strike: 60000, Expiry: d7, AnnualizedYield: 0.30, MinSize: 0.001},
		50000, 1.0, yTestAP, ypF, npTest)
	if e.Verdict != "rejected" || e.Reason != "anchor_below" {
		t.Fatalf("绝价地板律失败(市崩底价锚不跟跌): %s/%s", e.Verdict, e.Reason)
	}
}

// TestRankQuotesOrder 报价排序面锚：过闸组锚档邻近升序排前（近档高息
// 在前），拒组殿后 APR 降序——远档薄息垫底现形。
func TestRankQuotesOrder(t *testing.T) {
	spot := 100000.0
	ps := []Product{
		{ProductID: "far-pass", Uly: "BTC-USD", Direction: "C", Strike: 160000,
			Expiry: d7, AnnualizedYield: 0.30, MinSize: 0.001}, // 过闸远档
		{ProductID: "near-pass", Uly: "BTC-USD", Direction: "C", Strike: 117000,
			Expiry: d7, AnnualizedYield: 0.12, MinSize: 0.001}, // 过闸近档低息
		{ProductID: "near-pass-hi", Uly: "BTC-USD", Direction: "C", Strike: 116000,
			Expiry: d7, AnnualizedYield: 0.25, MinSize: 0.001}, // 过闸近档高息
		{ProductID: "thin-reject", Uly: "BTC-USD", Direction: "C", Strike: 200000,
			Expiry: d7, AnnualizedYield: 0.01, MinSize: 0.001}, // 薄息拒殿后
	}
	availOf := func(Product) (float64, bool) { return 1.0, true }
	spotOf := func(Product) float64 { return spot }
	rows := RankQuotes(ps, spotOf, availOf, yTestAP, ypTest, npTest)
	if len(rows) != 4 {
		t.Fatalf("rows=%d", len(rows))
	}
	// 过闸三在前：锚档邻近升序——116000/117000（距锚115000 <2%）先于
	// 160000（距锚39%）；同近档按 APR 降序→near-pass-hi 先。
	if rows[0].ProductID != "near-pass-hi" || rows[1].ProductID != "near-pass" ||
		rows[2].ProductID != "far-pass" {
		t.Fatalf("过闸组排序错: %s %s %s", rows[0].ProductID, rows[1].ProductID, rows[2].ProductID)
	}
	if rows[3].ProductID != "thin-reject" || rows[3].Pass {
		t.Fatalf("拒组殿底现形错: %+v", rows[3])
	}
	if rows[0].Tier != "near" || rows[2].Tier != "far" {
		t.Fatalf("邻近档标注错: %s/%s", rows[0].Tier, rows[2].Tier)
	}
}
