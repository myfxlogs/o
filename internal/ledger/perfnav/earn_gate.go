package perfnav

import "strings"

// earn_gate.go —— Earn recon 完备性闸+ADDENDUM A1 计费绑定
// （strike.go 拆出过行闸棘轮）。

// earnReconGates official（非 intraday）Earn 腿闸：
//   - 闸⑦ 本金流未核/未建模腿（CTO 裁定①——amt 跳变可含申购/
//     赎回本金流，非纯利息滚入；USDT 实证 118.90425409 Earn
//     申购）。collector 已建 EarnRecon 但 PrincipalQtyProven
//     =false=禁输出精确 EpochPrincipalQty——按腿必需性
//     fail-closed→rejected_incomplete；
//   - A1（CTO ADDENDUM 裁定）：official 计费 qty 必须绑定
//     proven recon——本金腿 AssetQty=EpochPrincipalQty、应计
//     腿 AssetQty=EpochAccruedQty，不等=rejected；应计腿无
//     recon/应计 nil=不得计费 rejected；earn_principal 语义腿
//     无 recon=official 禁计费。
//
// intraday shadow 探索面豁免（shadow 本就不得转正）。
func earnReconGates(a *StrikeAssembly, intraday bool) {
	if intraday {
		return
	}
	for _, cl := range a.Counted {
		l := cl.Leg
		if !cl.Counted || !cl.InScope {
			continue
		}
		isAccrual := l.SourceType == SrcEarnAccrual
		if l.EarnRecon != nil && !isAccrual {
			r := l.EarnRecon
			if !r.PrincipalQtyProven {
				rs := r.PrincipalUnprovenRsn
				if rs == "" {
					rs = "unproven"
				}
				a.MissingLegs = append(a.MissingLegs, MissingLeg{
					Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
					ScopeState: l.ScopeState,
					Reason:     "earn_principal_flow_unproven:" + rs,
				})
				continue
			}
			if l.AssetQty == nil || r.EpochPrincipalQty == nil ||
				l.AssetQty.Cmp(r.EpochPrincipalQty) != 0 {
				a.MissingLegs = append(a.MissingLegs, MissingLeg{
					Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
					ScopeState: l.ScopeState,
					Reason:     "earn_principal_qty_mismatch_recon",
				})
			}
		}
		if isAccrual {
			r := l.EarnRecon
			switch {
			case r == nil || r.EpochAccruedQty == nil:
				a.MissingLegs = append(a.MissingLegs, MissingLeg{
					Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
					ScopeState: l.ScopeState,
					Reason:     "earn_accrual_recon_or_accrued_absent",
				})
			case l.AssetQty == nil || l.AssetQty.Cmp(r.EpochAccruedQty) != 0:
				a.MissingLegs = append(a.MissingLegs, MissingLeg{
					Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
					ScopeState: l.ScopeState,
					Reason:     "earn_accrual_qty_mismatch_recon",
				})
			}
		}
		if l.EarnRecon == nil && !isAccrual &&
			strings.HasPrefix(l.LegKey, "earn_principal:") {
			a.MissingLegs = append(a.MissingLegs, MissingLeg{
				Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
				ScopeState: l.ScopeState,
				Reason:     "earn_principal_recon_absent",
			})
		}
	}
}
