package perfnav

import (
	"math/big"
	"testing"
	"time"
)

// flow_test.go —— 验收①：owner 入金/出金按 nav_per_unit 发/赎份额，
// 单位净值不因定价正确的资金流跳动（份额对价流时点冻结）。

var flowTS = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

// TestPriceFlowSubscriptionOwnerDeposit owner 入金按 pre_flow npu 发
// 份额——入金后 (net+amount)/(units+Δunits) 恒=npu（净值不跳变）。
func TestPriceFlowSubscriptionOwnerDeposit(t *testing.T) {
	preUnits := RatMust("12354.2889")
	preNet := RatMust("12354.2889") // npu=1.0
	f := FlowRecord{
		FlowTS: flowTS, NavDate: flowTS, FlowType: FlowSubscription,
		AmountUSD: RatMust("1000"), DedupeKey: "dep-1",
	}
	p, err := PriceFlow(preUnits, preNet, f)
	if err != nil {
		t.Fatalf("PriceFlow: %v", err)
	}
	// npu=1 → 1000 USD 发 1000 份额
	if p.UnitsDelta.Cmp(RatMust("1000")) != 0 {
		t.Fatalf("units_delta=%s want 1000", RatDecimal(p.UnitsDelta, 8))
	}
	if p.NavPerUnitUsed.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("npu_used=%s want 1", RatDecimal(p.NavPerUnitUsed, 8))
	}
	// 净值不变量：流后 (net+amount)/(units+Δ)=npu 恒成立
	newUnits, _ := ApplyFlowUnits(preUnits, []FlowRecord{{UnitsDelta: p.UnitsDelta}})
	newNet := RatAdd(preNet, p.AmountUSD)
	postNPU, err := RatQuo(newNet, newUnits)
	if err != nil {
		t.Fatalf("post npu: %v", err)
	}
	if postNPU.Cmp(p.NavPerUnitUsed) != 0 {
		t.Fatalf("入金污染净值：post=%s used=%s", RatDecimal(postNPU, 8), RatDecimal(p.NavPerUnitUsed, 8))
	}

	// 非 1 npu 案：preNet=11000/units=10000 → npu=1.1；入金 550→Δ=500
	p2, err := PriceFlow(RatMust("10000"), RatMust("11000"), FlowRecord{
		FlowTS: flowTS, NavDate: flowTS, FlowType: FlowSubscription,
		AmountUSD: RatMust("550"),
	})
	if err != nil {
		t.Fatalf("PriceFlow2: %v", err)
	}
	if p2.UnitsDelta.Cmp(RatMust("500")) != 0 {
		t.Fatalf("units_delta=%s want 500（550/1.1）", RatDecimal(p2.UnitsDelta, 8))
	}
	if p2.NavPerUnitUsed.Cmp(RatMust("1.1")) != 0 {
		t.Fatalf("npu_used=%s want 1.1", RatDecimal(p2.NavPerUnitUsed, 8))
	}
}

// TestPriceFlowRedemption owner 出金按 npu 兑付——赎回金额=
// redeemed_units×pre_flow_nav_per_unit；份额扣减净值不变。
func TestPriceFlowRedemption(t *testing.T) {
	p, err := PriceFlow(RatMust("10000"), RatMust("11000"), FlowRecord{
		FlowTS: flowTS, NavDate: flowTS, FlowType: FlowRedemption,
		UnitsDelta: RatMust("-1000"),
	})
	if err != nil {
		t.Fatalf("PriceFlow: %v", err)
	}
	// amount = 1000×1.1 = 1100
	if p.AmountUSD.Cmp(RatMust("1100")) != 0 {
		t.Fatalf("redeem amount=%s want 1100", RatDecimal(p.AmountUSD, 8))
	}
	if p.UnitsDelta.Cmp(RatMust("-1000")) != 0 {
		t.Fatalf("units_delta=%s want -1000", RatDecimal(p.UnitsDelta, 8))
	}
	// 兑付后净值不变量：(11000−1100)/(10000−1000)=1.1
	newUnits := RatSub(RatMust("10000"), RatMust("1000"))
	newNet := RatSub(RatMust("11000"), p.AmountUSD)
	post, _ := RatQuo(newNet, newUnits)
	if post.Cmp(p.NavPerUnitUsed) != 0 {
		t.Fatalf("赎回污染净值：post=%s", RatDecimal(post, 8))
	}
}

// TestPriceFlowOwnerIntervention owner 手动交易盈亏——amount 直进
// 净资产改 npu 但归因单列（machine edge 剔除面）；units_delta=0。
func TestPriceFlowOwnerIntervention(t *testing.T) {
	p, err := PriceFlow(RatMust("10000"), RatMust("11000"), FlowRecord{
		FlowTS: flowTS, NavDate: flowTS, FlowType: FlowOwnerAdjust,
		AmountUSD: RatMust("-50"), UnitsDelta: RatMust("0"),
	})
	if err != nil {
		t.Fatalf("PriceFlow: %v", err)
	}
	if p.AmountUSD.Cmp(RatMust("-50")) != 0 || p.UnitsDelta.Sign() != 0 {
		t.Fatalf("owner adjust 透传错 amount=%s units=%s",
			RatDecimal(p.AmountUSD, 8), RatDecimal(p.UnitsDelta, 8))
	}
}

// TestPriceFlowRejects 方向/零值校验——subscription amount≤0、
// redemption units_delta≥0、pre_units≤0 全拒。
func TestPriceFlowRejects(t *testing.T) {
	cases := []struct {
		name       string
		preU, preN string
		f          FlowRecord
	}{
		{"sub零额", "100", "100", FlowRecord{FlowType: FlowSubscription, AmountUSD: RatMust("0")}},
		{"red正delta", "100", "100", FlowRecord{FlowType: FlowRedemption, UnitsDelta: RatMust("5")}},
		{"pre_units零", "0", "100", FlowRecord{FlowType: FlowSubscription, AmountUSD: RatMust("10")}},
		{"未知类型", "100", "100", FlowRecord{FlowType: "airdrop"}},
	}
	for _, c := range cases {
		c.f.FlowTS, c.f.NavDate = flowTS, flowTS
		if _, err := PriceFlow(RatMust(c.preU), RatMust(c.preN), c.f); err == nil {
			t.Fatalf("%s: 应拒未拒", c.name)
		}
	}
}

// TestApplyFlowUnitsMulti 份额台账序贯累计——多流合计推进。
func TestApplyFlowUnitsMulti(t *testing.T) {
	u, err := ApplyFlowUnits(RatMust("100"), []FlowRecord{
		{UnitsDelta: RatMust("10")},
		{UnitsDelta: RatMust("-3")},
		{}, // owner adjust units_delta=nil 跳过
		{UnitsDelta: RatMust("2.5")},
	})
	if err != nil {
		t.Fatalf("ApplyFlowUnits: %v", err)
	}
	if u.Cmp(RatMust("109.5")) != 0 {
		t.Fatalf("units=%s want 109.5", RatDecimal(u, 8))
	}
}
