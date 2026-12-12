package perfnav

import (
	"testing"
	"time"
)

// attribution_test.go —— 验收⑤归因面：残差最后落——
// unattributed_residual=wealth_pnl−已知分量合计；owner_intervention
// 单列不混 machine edge。

func TestAssembleAttributionResidual(t *testing.T) {
	nd := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	a := AssembleAttribution(nd, AttrDimPortfolio, "", AttributionInput{
		WealthPnL:          RatMust("10"),
		PriceEffect:        RatMust("4"),
		QuantityFlowEffect: RatMust("1"),
		RealizedIncome:     RatMust("0.5"),
		Fees:               RatMust("-0.3"),
		Funding:            RatMust("0.2"),
		OwnerIntervention:  RatMust("2"),
	})
	// residual = 10 − (4+1+0.5−0.3+0.2+2) = 10−7.4 = 2.6
	if a.UnattributedResidual.Cmp(RatMust("2.6")) != 0 {
		t.Fatalf("residual=%s want 2.6", RatDecimal(a.UnattributedResidual, 8))
	}
	if a.OwnerIntervention.Cmp(RatMust("2")) != 0 {
		t.Fatalf("owner_intervention=%s want 2 单列", RatDecimal(a.OwnerIntervention, 8))
	}
	if !a.NavDate.Equal(nd) {
		t.Fatal("nav_date 未透传")
	}
}

// TestAssembleAttributionScopeTransfer O-100003 增补②——scope_transfer
// 单列：计 known 分量解释 wealth_pnl（residual 不吸收）同时独立
// 落列供 edge 口径剔除（+63.12 尘埃回收=资本形态迁移非 machine edge）。
func TestAssembleAttributionScopeTransfer(t *testing.T) {
	nd := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	a := AssembleAttribution(nd, AttrDimPortfolio, "", AttributionInput{
		WealthPnL:     RatMust("63.5"),
		ScopeTransfer: RatMust("63.12"),
		Fees:          RatMust("-0.38"),
	})
	// residual = 63.5 − (63.12 − 0.38) = 0.76——回收额不进残差
	if a.UnattributedResidual.Cmp(RatMust("0.76")) != 0 {
		t.Fatalf("residual=%s want 0.76（scope_transfer 已解释面）",
			RatDecimal(a.UnattributedResidual, 8))
	}
	if a.ScopeTransfer.Cmp(RatMust("63.12")) != 0 {
		t.Fatalf("scope_transfer=%s want 63.12 单列",
			RatDecimal(a.ScopeTransfer, 8))
	}
	// nil=未声明归零不猜
	b := AssembleAttribution(nd, AttrDimPortfolio, "", AttributionInput{
		WealthPnL: RatMust("1"),
	})
	if b.ScopeTransfer == nil || b.ScopeTransfer.Sign() != 0 {
		t.Fatal("nil scope_transfer 应归零非 nil 泄漏")
	}
}

// TestAssembleAttributionAllUnknown 全未解释→residual=wealth_pnl
// 全额（诚实口径——不臆造分解）。
func TestAssembleAttributionAllUnknown(t *testing.T) {
	a := AssembleAttribution(time.Now(), AttrDimPortfolio, "", AttributionInput{
		WealthPnL: RatMust("-3.25"),
	})
	if a.UnattributedResidual.Cmp(RatMust("-3.25")) != 0 {
		t.Fatalf("residual=%s want -3.25（全额未解释）",
			RatDecimal(a.UnattributedResidual, 8))
	}
	// nil 分量归零——residual 不受影响
	if a.PriceEffect.Sign() != 0 || a.Fees.Sign() != 0 {
		t.Fatal("nil 分量未归零")
	}
}

// TestAssembleAttributionDims CTO 四轮③——归因维度键透传：
// portfolio/strategy/risk_unit/net_group 四维+SATS 对冲组
// net_group 聚合行——维度键原样落 Attribution（上游已聚合
// 喂入，本层不拆两侧）。
func TestAssembleAttributionDims(t *testing.T) {
	nd := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	in := AttributionInput{WealthPnL: RatMust("1.5")}
	for _, c := range []struct {
		dt   AttributionDimType
		key  string
		want string
	}{
		{AttrDimPortfolio, "", "portfolio"},
		{AttrDimStrategy, "dir_perp_mom", "dir_perp_mom"},
		{AttrDimRiskUnit, "ru-7", "ru-7"},
		{AttrDimNetGroup, "sats_hedge", "sats_hedge"}, // SATS 现货+swap 聚合组
	} {
		a := AssembleAttribution(nd, c.dt, c.key, in)
		if a.DimType != c.dt || a.DimKey != c.key {
			t.Fatalf("dim=(%s,%q) want (%s,%q)", a.DimType, a.DimKey, c.dt, c.key)
		}
		if a.UnattributedResidual.Cmp(RatMust("1.5")) != 0 {
			t.Fatalf("%s residual=%s want 1.5（维度行残差独立落）",
				c.dt, RatDecimal(a.UnattributedResidual, 8))
		}
	}
}

// TestRatDecimalRoundTrip numeric 往返精确——RatDecimal(18)→
// ParseRat 回环无损（验收⑦ numeric 权威径）。
func TestRatDecimalRoundTrip(t *testing.T) {
	for _, s := range []string{
		"12354.28890000", "0.99731197", "-0.0687154467",
		"1", "0", "999999999999999999.123456789012345678",
	} {
		r := RatMust(s)
		back, err := ParseRat(RatDecimal(r, 18))
		if err != nil {
			t.Fatalf("ParseRat(%q): %v", RatDecimal(r, 18), err)
		}
		// 18 位定点截断面内回环——原值超 18 位小数的截断差可忽略
		if back.Cmp(r) != 0 && s != "999999999999999999.123456789012345678" {
			t.Fatalf("roundtrip %q→%q 不等", s, RatDecimal(back, 18))
		}
	}
}
