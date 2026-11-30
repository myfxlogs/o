// btcdisp_test.go —— O-49274 锚测：四策略比价评分（spec 钦定——
// 期望收益评分+敞口标注+排序+缺位显形；纯函数面零 DB 零处置腿）。
package dcd

import "testing"

// TestScoreDispFourStrategies 四策略枚举锚：裸持基准0/DCD梯期望净分/
// OKX对冲 funding carry/BTC理财率缺席显形——排序 desc+敞口标注齐。
func TestScoreDispFourStrategies(t *testing.T) {
	f8 := 0.0001 // +0.01%/期——空头收 funding
	in := DispInput{
		Spot: 100000, BTCAmount: 0.1, HorizonDays: 30, Sigma: 0.6, FeeBps: 10,
		Funding8h: &f8, EarnBTC: nil,
		Legs: []DispLeg{
			{ProductID: "l1", Strike: 115000, APR: 0.20, TermDays: 14},
			{ProductID: "l2", Strike: 125000, APR: 0.15, TermDays: 30},
			{ProductID: "l3", Strike: 105000, APR: 0.50, TermDays: 7},  // <10% OTM 档外剔
			{ProductID: "l4", Strike: 140000, APR: 0.01, TermDays: 30}, // >30% OTM 档外剔
		},
	}
	rows := ScoreDisp(in)
	if len(rows) != 4 {
		t.Fatalf("rows=%d want 4", len(rows))
	}
	byName := map[string]DispRow{}
	for _, r := range rows {
		byName[r.Strategy] = r
	}
	// 裸持=基准锚零分+全敞口。
	if *byName["bare_hold"].ScoreAPR != 0 ||
		byName["bare_hold"].Exposure != "delta_long_unhedged" {
		t.Fatalf("裸持基准错: %+v", byName["bare_hold"])
	}
	// DCD 梯=两腿在册（l3/l4 档外剔）——隐含σ面(l1 σ≈0.61/l2 σ≈0.66)
	// 中位σ_mkt定价让渡：公允报价→近零分（息率≈让渡成本不美化）。
	d := byName["dcd_ladder"]
	if d.ScoreAPR == nil {
		t.Fatalf("DCD 梯行应评分: %+v", d)
	}
	if d.Components["sigma_mkt"] <= 0 || d.Components["sigma_mkt"] > 3 {
		t.Fatalf("隐含σ面缺席: %+v", d.Components)
	}
	if d.PExercise == nil || *d.PExercise <= 0 || *d.PExercise >= 1 {
		t.Fatalf("被卖走概率档异常: %v", d.PExercise)
	}
	if d.Components["legs"] != 2 {
		t.Fatalf("档外腿未剔: legs=%v", d.Components["legs"])
	}
	if d.Exposure != "delta_long_upside_capped_10_30pct" {
		t.Fatalf("敞口标注错: %s", d.Exposure)
	}
	// OKX 对冲=funding carry−费 APR 化——0.0001×1095≈10.95%−费>0。
	h := byName["okx_hedge"]
	if h.ScoreAPR == nil || *h.ScoreAPR <= 0.05 {
		t.Fatalf("对冲腿 funding carry 应显著正: %+v", h)
	}
	if h.Exposure != "delta_neutral_perp_short" {
		t.Fatalf("对冲敞口标注错: %s", h.Exposure)
	}
	// BTC 理财率缺席=unevaluable 显形（nil 分沉底）。
	sv := byName["btc_savings"]
	if sv.ScoreAPR != nil || sv.Note == "" {
		t.Fatalf("理财率缺席应显形: %+v", sv)
	}
	// 排序：非 nil desc 在前 nil 沉底。
	for i := 1; i < len(rows); i++ {
		if rows[i-1].ScoreAPR == nil && rows[i].ScoreAPR != nil {
			t.Fatalf("nil 未沉底: %v vs %v", rows[i-1].Strategy, rows[i].Strategy)
		}
	}
	// 裁定前零处置=纯函数结构保证——本测零 DB/venue 调用即实证。
}

// TestScoreDispFundingAbsent 对冲判据缺位显形锚：funding nil→
// unevaluable 不臆造 carry。
func TestScoreDispFundingAbsent(t *testing.T) {
	rows := ScoreDisp(DispInput{Spot: 100000, BTCAmount: 0.1, Funding8h: nil})
	for _, r := range rows {
		if r.Strategy == "okx_hedge" {
			if r.ScoreAPR != nil || r.Note != "funding_rate_absent——判据缺位不臆造" {
				t.Fatalf("对冲缺位显形错: %+v", r)
			}
			return
		}
	}
	t.Fatal("okx_hedge 行缺席")
}

// TestScoreDispNoLegs 空腿集显形锚：无合格 DCD 腿→0 分+note 不臆造。
func TestScoreDispNoLegs(t *testing.T) {
	f8 := 0.0001
	rows := ScoreDisp(DispInput{Spot: 100000, BTCAmount: 0.1,
		Funding8h: &f8, Legs: []DispLeg{
			{ProductID: "x", Strike: 50000, APR: 0.5, TermDays: 10}, // ITM 档外
		}})
	for _, r := range rows {
		if r.Strategy == "dcd_ladder" {
			if r.ScoreAPR != nil || r.Note != "no_qualifying_legs——虚值10-30%档零在册" {
				t.Fatalf("空腿显形错: %+v", r)
			}
			return
		}
	}
	t.Fatal("dcd_ladder 行缺席")
}

// TestScoreDispRichQuotes 富溢价显分锚：l_r 报价 σ_i 明显高于
// 微笑水平→σ_mkt 定价下真富腿正分（价差正期望显形——公允
// 报价近零的对照锚在 FourStrategies 案）。
func TestScoreDispRichQuotes(t *testing.T) {
	rows := ScoreDisp(DispInput{
		Spot: 100000, BTCAmount: 0.1, HorizonDays: 30, Sigma: 0.6,
		Legs: []DispLeg{
			{ProductID: "rich", Strike: 115000, APR: 0.60, TermDays: 14}, // 报价超富——σ_i 远高中位
			{ProductID: "fair", Strike: 125000, APR: 0.15, TermDays: 30}, // 公允档
		},
	})
	for _, r := range rows {
		if r.Strategy != "dcd_ladder" {
			continue
		}
		if r.ScoreAPR == nil || *r.ScoreAPR <= 0 {
			t.Fatalf("富溢价腿应正分: %+v", r)
		}
		return
	}
	t.Fatal("dcd_ladder 行缺席")
}

// TestScoreDispNegativeFunding 负费率反向锚：funding<0 空头付息→
// carry 转负显形（不夹零不美化）。
func TestScoreDispNegativeFunding(t *testing.T) {
	f8 := -0.0002
	rows := ScoreDisp(DispInput{Spot: 100000, BTCAmount: 0.1, Funding8h: &f8})
	for _, r := range rows {
		if r.Strategy == "okx_hedge" && r.ScoreAPR != nil && *r.ScoreAPR >= 0 {
			t.Fatalf("负 funding 不应非负: %v", *r.ScoreAPR)
		}
	}
}
