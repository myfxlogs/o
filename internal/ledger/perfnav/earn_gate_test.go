package perfnav

import (
	"math/big"
	"strings"
	"testing"
	"time"
)

// earn_gate_test.go —— 八轮 FIX2 回归：双步锚链负例（S1/S2/S4/S5
// 合成闭合形态+epoch 前两小时内有流+缺 R₋₂）与 A1 成对绑定
// 装配案 A–J（COS probe_r7b/r7c 转正为仓内回归）。

// shiftAmtFrom 行 amt 整体平移——模拟未申报本金流对结算行
// amt 序列的同幅扰动（COS probe shiftFrom 同构）。
func shiftAmtFrom(rows []LendingHistoryRow, after time.Time, delta string) []LendingHistoryRow {
	out := append([]LendingHistoryRow(nil), rows...)
	for i := range out {
		if out[i].TS.After(after) {
			out[i].Amt = new(big.Rat).Add(out[i].Amt, RatMust(delta))
		}
	}
	return out
}

// TestEarnReconAnchorChainFIX2 FIX2①双步锚链回归——首小时未申报
// 赎回同源扰动（P_back 与 R1.Amt 同幅下移，主闭环照 tie 假
// proven）由 ρ0/ρ1 双步锚拍出：
//
//	S1=USDT 变体A（赎回落 R1 起下移→ρ1 破）；S4=USDT 变体B
//	（赎回落 R0 起下移→ρ0 破）；S2=FIL 变体A；S5=DOGE 变体A；
//	另两例：epoch 前两小时内有流（申购 ts≤epoch 不可申报——
//	流窗闸管不到，只能由锚链兜底）；缺 R₋₂=anchor_chain_absent。
func TestEarnReconAnchorChainFIX2(t *testing.T) {
	type caze struct {
		name   string
		inv    string
		rows   []LendingHistoryRow
		flow   EarnFlowCheck
		wantRS string
	}
	cases := []caze{
		{"S1 USDT 变体A: 00:02未申报赎回50(R1起下移→ρ1)",
			"7251.2087142",
			shiftAmtFrom(usdtRows(), reconEpoch.Add(time.Hour), "-50"),
			usdtSubFlow(), "anchor_chain_disturbed"},
		{"S4 USDT 变体B: 整点→R0缝内赎回50(R0起下移→ρ0)",
			"7251.2087142",
			shiftAmtFrom(usdtRows(), reconEpoch, "-50"),
			usdtSubFlow(), "anchor_chain_disturbed"},
		{"S2 FIL 变体A: 未申报赎回0.0005",
			"0.60594117",
			shiftAmtFrom(filRows(), reconEpoch.Add(time.Hour), "-0.0005"),
			zeroFlow(), "anchor_chain_disturbed"},
		{"S5 DOGE 变体A: 未申报赎回100",
			"195.40620018",
			shiftAmtFrom(dogeRows(), reconEpoch.Add(time.Hour), "-100"),
			zeroFlow(), "anchor_chain_disturbed"},
		{"epoch前两小时内有流(申购ts<=epoch不可申报→ρ0兜底)",
			"7351.2087142",
			shiftAmtFrom(usdtRows(), reconEpoch, "+50"),
			usdtSubFlow(), "anchor_chain_disturbed"},
	}
	for _, c := range cases {
		asset := "USDT"
		switch {
		case strings.HasPrefix(c.name, "S2"):
			asset = "FIL"
		case strings.HasPrefix(c.name, "S5"):
			asset = "DOGE"
		}
		recon, err := ReconstructEarnEpochPrincipal(
			RatMust(c.inv), reconCutoff, c.rows, reconEpoch, asset, "t", c.flow)
		if err != nil {
			t.Fatalf("%s: Reconstruct err=%v", c.name, err)
		}
		if recon.PrincipalQtyProven || recon.EpochPrincipalQty != nil {
			t.Fatalf("%s: 同源扰动应 unproven——EpochPrincipalQty 禁精确值", c.name)
		}
		if !strings.Contains(recon.PrincipalUnprovenRsn, c.wantRS) {
			t.Fatalf("%s: rsn=%q want 含 %q", c.name, recon.PrincipalUnprovenRsn, c.wantRS)
		}
		// ρ 留痕：扰动案 AnchorRho0/1 必须落账自带对拍证据
		if recon.AnchorRho0 == nil || recon.AnchorRho1 == nil {
			t.Fatalf("%s: ρ 留痕缺席 %+v", c.name, recon)
		}
	}
	// 缺 R₋₂——锚链缺席 unproven（rm2 窗唯一行剔除）
	noRm2 := []LendingHistoryRow{}
	for _, r := range usdtRows() {
		if !r.TS.Equal(mustTime("2026-12-09T22:05:21+00:00")) {
			noRm2 = append(noRm2, r)
		}
	}
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("7301.2087142"), reconCutoff, noRm2, reconEpoch, "USDT", "t", usdtSubFlow())
	if err != nil {
		t.Fatalf("缺R₋₂案 err=%v", err)
	}
	if recon.PrincipalQtyProven ||
		!strings.Contains(recon.PrincipalUnprovenRsn, "anchor_chain_absent") ||
		!strings.Contains(recon.PrincipalUnprovenRsn, "rm2") {
		t.Fatalf("缺R₋₂应 unproven anchor_chain_absent:rm2 得 %q",
			recon.PrincipalUnprovenRsn)
	}
}

// TestEarnReconPairingAssemblyFIX2 FIX2②成对绑定装配案 A–J
// （COS probe_r7b 转正）：A=正确成对 official；B–I 全
// rejected_incomplete；J=intraday shadow 豁免。
func TestEarnReconPairingAssemblyFIX2(t *testing.T) {
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("7301.2087142"), reconCutoff, usdtRows(), reconEpoch,
		"USDT", "forensics", usdtSubFlow())
	if err != nil || !recon.PrincipalQtyProven {
		t.Fatalf("recon: %v", err)
	}
	unproven, err := ReconstructEarnEpochPrincipal(
		RatMust("7301.1803054741155594"), reconCutoff, usdtRows(), reconEpoch,
		"USDT", "forensics", usdtSubFlow())
	if err != nil || unproven.PrincipalQtyProven {
		t.Fatalf("unproven recon: %v", err)
	}
	dogeRecon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch,
		"DOGE", "forensics", zeroFlow())
	if err != nil || !dogeRecon.PrincipalQtyProven {
		t.Fatalf("doge recon: %v", err)
	}
	one := RatMust("1")
	mk := func(asset, qty string, st SourceType, key string, rc *EarnEpochRecon) InputLeg {
		return InputLeg{Venue: "okx", AccountID: "earn", Asset: asset,
			AssetQty: RatMust(qty), LiabilityQty: RatMust("0"),
			PriceUSD: one, SourceType: st, SourceTS: reconCutoff,
			ScopeState: ScopeActive, ValuationModel: ValSpotMark,
			Confidence: ConfHigh, NetRole: NetStandalone, LegKey: key,
			ScopeDeployable: true, EarnRecon: rc, EvidenceRef: "e"}
	}
	reqAt := func(intraday bool, legs ...InputLeg) StrikeRequest {
		r := req("7182.21965007", legs)
		r.NavDate = reconEpoch
		r.StrikeTS = reconEpoch
		r.Intraday = intraday
		return r
	}
	P := RatDecimal(recon.EpochPrincipalQty, 18)
	A := RatDecimal(recon.EpochAccruedQty, 18)
	inv := "7301.2087142"
	cases := []struct {
		name   string
		req    StrikeRequest
		want   StrikeState
		wantRS string // MissingLegs 须含子串（""=不校验）
	}{
		{"A 正确成对(本金+应计同recon)", reqAt(false,
			mk("USDT", P, SrcVenueAPI, "earn_principal:usdt", recon),
			mk("USDT", A, SrcEarnAccrual, "earn_accrual:usdt", recon)),
			StrikeOfficial, ""},
		{"B 本金腿=原始inventory,recon照挂", reqAt(false,
			mk("USDT", inv, SrcVenueAPI, "earn_principal:usdt", recon),
			mk("USDT", A, SrcEarnAccrual, "earn_accrual:usdt", recon)),
			StrikeRejectedIncomplete, "earn_principal_qty_mismatch_recon"},
		{"C 应计腿=100 无recon", reqAt(false,
			mk("USDT", P, SrcVenueAPI, "earn_principal:usdt", recon),
			mk("USDT", "100", SrcEarnAccrual, "earn_accrual:usdt", nil)),
			StrikeRejectedIncomplete, "earn_position_pairing_broken"},
		{"D 本金腿偏1e-9", reqAt(false,
			mk("USDT", "7182.205572651", SrcVenueAPI, "earn_principal:usdt", recon),
			mk("USDT", A, SrcEarnAccrual, "earn_accrual:usdt", recon)),
			StrikeRejectedIncomplete, "earn_principal_qty_mismatch_recon"},
		{"E 应计腿挂recon;本金腿无recon键=earn_principal", reqAt(false,
			mk("USDT", inv, SrcVenueAPI, "earn_principal", nil),
			mk("USDT", A, SrcEarnAccrual, "earn_accrual", recon)),
			StrikeRejectedIncomplete, "earn_position_pairing_broken"},
		{"F 同E但本金腿键=savings", reqAt(false,
			mk("USDT", inv, SrcVenueAPI, "savings", nil),
			mk("USDT", A, SrcEarnAccrual, "earn_accrual", recon)),
			StrikeRejectedIncomplete, "earn_position_pairing_broken"},
		{"G 应计腿挂unproven recon;本金腿无recon", reqAt(false,
			mk("USDT", inv, SrcVenueAPI, "savings", nil),
			mk("USDT", A, SrcEarnAccrual, "earn_accrual", unproven)),
			StrikeRejectedIncomplete, "earn_principal_flow_unproven"},
		{"H 只有应计腿(挂proven recon)", reqAt(false,
			mk("USDT", A, SrcEarnAccrual, "earn_accrual", recon)),
			StrikeRejectedIncomplete, "earn_position_pairing_broken"},
		{"I USDT腿挂DOGE recon(异资产证据)", reqAt(false,
			mk("USDT", "295.40612570", SrcVenueAPI, "earn_principal:usdt", dogeRecon),
			mk("USDT", "0.00001146", SrcEarnAccrual, "earn_accrual:usdt", dogeRecon)),
			StrikeRejectedIncomplete, "earn_recon_asset_mismatch"},
		{"J intraday: B形态(探索面豁免)", reqAt(true,
			mk("USDT", inv, SrcVenueAPI, "earn_principal:usdt", recon),
			mk("USDT", A, SrcEarnAccrual, "earn_accrual:usdt", recon)),
			StrikeShadow, ""},
	}
	for _, c := range cases {
		a, err := Assemble(c.req)
		if err != nil {
			t.Fatalf("%s: Assemble err=%v", c.name, err)
		}
		if a.State != c.want {
			t.Fatalf("%s: state=%s want %s missing=%+v",
				c.name, a.State, c.want, a.MissingLegs)
		}
		if c.wantRS != "" {
			found := false
			for _, m := range a.MissingLegs {
				if strings.Contains(m.Reason, c.wantRS) {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s: MissingLegs 缺 %q: %+v", c.name, c.wantRS, a.MissingLegs)
			}
		}
	}
}
