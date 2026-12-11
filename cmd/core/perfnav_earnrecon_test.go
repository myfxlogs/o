package main

// perfnav_earnrecon_test.go —— O-100003 B2 Earn epoch recon 接线
// 验收：stub lending-history+bills 读件→perfnavEarnOfficialLegs
// →principal/accrual 成对腿+recon proven/unproven 面。锚链夹具
// 按 FIX2 双步锚窗（R₋₂∈(E−2h,E−1h]/R₋₁∈(E−1h,E]/R0∈(E,E+1h)/
// R1∈(E+1h,E+2h)）逐窗唯一行+ρ=0 恒等式构造。

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/ledger/perfnav"
	"o/internal/trading/okxexec"
)

// earnReconFixture 双步锚链恒等夹具——earnings 全行=e，amt 沿
// 滚入律递增：amt(R0)=amt(R₋₁)+e、amt(R1)=amt(R0)+e →ρ0=ρ1=0；
// inventory=P_back+Σpost.earnings=R1.Amt+2e →闭环 diff=0 proven。
// epoch=2026-12-11 00:00Z，cutoff=01:15Z。
func earnReconFixture() (epoch, cutoff time.Time, lrows []okxexec.LendingRow, inventory string) {
	epoch = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	cutoff = epoch.Add(75 * time.Minute)
	e := "0.00000100"
	lrows = []okxexec.LendingRow{
		{Ccy: "DOGE", TsMs: epoch.Add(-90 * time.Minute).UnixMilli(), Amt: "100", Earnings: e, Rate: "0.05"},       // R₋₂ 22:30
		{Ccy: "DOGE", TsMs: epoch.Add(-30 * time.Minute).UnixMilli(), Amt: "100.5", Earnings: e, Rate: "0.05"},     // R₋₁ 23:30（兼 pre 锚）
		{Ccy: "DOGE", TsMs: epoch.Add(5 * time.Minute).UnixMilli(), Amt: "100.500001", Earnings: e, Rate: "0.05"},  // R0 00:05（兼 accrued 行）
		{Ccy: "DOGE", TsMs: epoch.Add(65 * time.Minute).UnixMilli(), Amt: "100.500002", Earnings: e, Rate: "0.05"}, // R1 01:05
	}
	return epoch, cutoff, lrows, "100.500004"
}

func earnStubReads(lrows []okxexec.LendingRow,
	lerr error) *perfnavReads {
	return &perfnavReads{
		lendingHist: func(context.Context, string, int64, int64, int) ([]okxexec.LendingRow, error) {
			return lrows, lerr
		},
		assetBills: func(context.Context, string) ([]perfnav.AssetBillRow, error) {
			return nil, nil // 零流——ZeroFlowVerified 面
		},
	}
}

func earnActiveScope(accountID string) perfnav.ScopeView {
	return perfnav.ScopeView{State: perfnav.ScopeActive, Registered: true, Deployable: true}
}

func earnPx(venue, accountID, asset string) (perfnav.PriceQuote, bool) {
	return perfnav.PriceQuote{Px: perfnav.RatMust("0.05"), Source: "test_px"}, true
}

// proven 面——双步锚链+零流声明+R1 闭环全过→principal/accrual
// 成对腿，AssetQty 绑 recon 数量，EarnRecon.Proven=true。
func TestPerfnavEarnReconProvenLegs(t *testing.T) {
	ctx := context.Background()
	epoch, cutoff, lrows, inv := earnReconFixture()
	svc := coreService{perfnavReads: earnStubReads(lrows, nil)}

	var miss []string
	addMiss := func(accountID, reason string) { miss = append(miss, reason) }
	legs := svc.perfnavEarnOfficialLegs(ctx, epoch, cutoff,
		[]okxEarnBal{{Ccy: "DOGE", Amt: inv}}, earnActiveScope, earnPx, addMiss)
	if len(miss) != 0 {
		t.Fatalf("miss=%v——proven 夹具不应产缺腿", miss)
	}
	if len(legs) != 2 {
		t.Fatalf("legs=%d——principal+accrual 应成对", len(legs))
	}
	var principal, accrual *perfnav.InputLeg
	for i := range legs {
		switch legs[i].LegKey {
		case "earn_principal:DOGE":
			principal = &legs[i]
		case "earn_accrual:DOGE":
			accrual = &legs[i]
		}
	}
	if principal == nil || accrual == nil {
		t.Fatalf("腿键缺失 legs=%+v", legs)
	}
	if principal.SourceType != perfnav.SrcVenueAPI ||
		accrual.SourceType != perfnav.SrcEarnAccrual {
		t.Fatalf("source_type 错 principal=%s accrual=%s",
			principal.SourceType, accrual.SourceType)
	}
	r := principal.EarnRecon
	if r == nil || !r.PrincipalQtyProven {
		t.Fatalf("recon 缺席/unproven rsn=%v", r)
	}
	if r.EpochTS.IsZero() || !r.EpochTS.Equal(epoch) {
		t.Fatalf("recon epoch=%v want %v", r.EpochTS, epoch)
	}
	if r.Asset != "DOGE" {
		t.Fatalf("recon asset=%q", r.Asset)
	}
	// AssetQty 绑定——principal=100.500002、accrual=0.000001。
	if principal.AssetQty == nil ||
		principal.AssetQty.Cmp(perfnav.RatMust("100.500002")) != 0 {
		t.Fatalf("principal qty=%v", principal.AssetQty)
	}
	if accrual.AssetQty == nil ||
		accrual.AssetQty.Cmp(perfnav.RatMust("0.000001")) != 0 {
		t.Fatalf("accrual qty=%v", accrual.AssetQty)
	}
	// canonical 同 recon——组级闸 sameEarnRecon 同字节判。
	if accrual.EarnRecon == nil ||
		accrual.EarnRecon.EpochPrincipalQty == nil ||
		accrual.EarnRecon.EpochPrincipalQty.Cmp(
			r.EpochPrincipalQty) != 0 {
		t.Fatal("accrual recon 与 principal recon 不同实例值")
	}
	// 组级闸直证——official req 装配不产 earn_* 缺腿因
	// （baseline 缺席因与本面无关——无 official 基准在册）。
	req := perfnav.StrikeRequest{
		NavDate: epoch, StrikeTS: epoch, Intraday: false,
		Legs: legs, UnitsOutstanding: perfnav.RatMust("1"),
	}
	a, err := perfnav.Assemble(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range a.MissingLegs {
		if strings.HasPrefix(m.Reason, "earn_") {
			t.Fatalf("proven recon 腿误产 earn 闸缺腿=%+v", m)
		}
	}
}

// unproven 面——lending 读败=MissingLeg 显式列，零腿产出
// （fail-closed 不裸库存腿冒充）。
func TestPerfnavEarnReconReadFailMissing(t *testing.T) {
	ctx := context.Background()
	epoch, cutoff, _, inv := earnReconFixture()
	svc := coreService{perfnavReads: earnStubReads(nil, context.DeadlineExceeded)}

	var miss []string
	legs := svc.perfnavEarnOfficialLegs(ctx, epoch, cutoff,
		[]okxEarnBal{{Ccy: "DOGE", Amt: inv}}, earnActiveScope, earnPx,
		func(_, reason string) { miss = append(miss, reason) })
	if len(legs) != 0 {
		t.Fatalf("读败产腿 legs=%+v", legs)
	}
	if len(miss) != 1 || !strings.Contains(miss[0], "earn_recon:") {
		t.Fatalf("miss=%v——应 earn_recon:* 显式列", miss)
	}
}

// 零余额——无仓不产腿不产 recon 不产缺腿。
func TestPerfnavEarnReconZeroSkip(t *testing.T) {
	ctx := context.Background()
	epoch, cutoff, _, _ := earnReconFixture()
	svc := coreService{perfnavReads: earnStubReads(nil, nil)}

	var miss []string
	legs := svc.perfnavEarnOfficialLegs(ctx, epoch, cutoff,
		[]okxEarnBal{{Ccy: "DOGE", Amt: "0"}}, earnActiveScope, earnPx,
		func(_, reason string) { miss = append(miss, reason) })
	if len(legs) != 0 || len(miss) != 0 {
		t.Fatalf("零余额 legs=%d miss=%v", len(legs), miss)
	}
}
