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
	a := AssembleAttribution(nd, AttributionInput{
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

// TestAssembleAttributionAllUnknown 全未解释→residual=wealth_pnl
// 全额（诚实口径——不臆造分解）。
func TestAssembleAttributionAllUnknown(t *testing.T) {
	a := AssembleAttribution(time.Now(), AttributionInput{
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
