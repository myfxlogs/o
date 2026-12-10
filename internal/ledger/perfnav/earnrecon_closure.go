package perfnav

import (
	"fmt"
	"math/big"
	"time"
)

// earnrecon_closure.go —— Earn epoch 本金前向闭环判定
// （earnrecon.go 拆出过行闸棘轮）。

// finishPrincipal 本金面收口——连续性闸+R1 前向闭环（CTO 六轮
// 裁定：proven 只能由恒等式对拍产生，ZeroFlowVerified/Flows
// 从此只是待验声明）：
//   - continuityRsn 非空：覆盖窗缺段/无 post-epoch 行=未证明
//     完整→unproven（优先——结构性证据缺口先于闭环判定）；
//   - epochTS 非整点→unproven epoch_not_on_hour；
//   - R1=唯一 post 行 ts∈(epoch+1h,epoch+2h)：缺席/不唯一/
//     Amt=nil→unproven forward_anchor_absent；
//   - out 流 ts∈(epoch,R1.ts]→unproven
//     forward_anchor_disturbed_by_redemption（首小时赎回扰动
//     前向锚——本轮 fail-closed 不扩票）；
//   - tol=(RowsSubtracted+len(PrincipalFlows)+1)×1e-8；
//     diff=P_back−R1.Amt；|diff|>tol→unproven closure_break
//     （EpochPrincipalQty=nil，diff/tol/锚值留痕入 hash）；
//   - |diff|≤tol→proven=true，EpochPrincipalQty=P_back。
//
// P_back=inventory−PostEpochInterest−netFlow（netFlow=逐流
// 声明派生净额；声明错由闭环兜底判 unproven）。
func finishPrincipal(recon *EarnEpochRecon, netFlow *big.Rat, flows []EarnPrincipalFlow, continuityRsn string, post []LendingHistoryRow, epochTS time.Time) *EarnEpochRecon {
	recon.NetPrincipalFlowQty = cloneRat(netFlow)
	recon.PrincipalFlows = flows
	unproven := func(rsn string) *EarnEpochRecon {
		recon.EpochPrincipalQty = nil
		recon.PrincipalQtyProven = false
		recon.PrincipalUnprovenRsn = rsn
		return recon
	}
	if continuityRsn != "" {
		return unproven("post_epoch_continuity_unproven:" + continuityRsn)
	}
	// epoch 非整点=借出小时边界无定义→闭环无锚（FIX §3.2 前置）。
	if epochTS.Minute() != 0 || epochTS.Second() != 0 || epochTS.Nanosecond() != 0 {
		return unproven("epoch_not_on_hour")
	}
	// P_back=inventory−Σpost earnings−Σ带符号流（in 减/out 加回）。
	var pBack *big.Rat
	if netFlow != nil {
		pBack = new(big.Rat).Sub(
			new(big.Rat).Sub(recon.InventoryQty, recon.PostEpochInterestQty),
			netFlow)
	} else {
		pBack = new(big.Rat).Sub(recon.InventoryQty, recon.PostEpochInterestQty)
	}
	if pBack.Sign() < 0 {
		return unproven("epoch_principal_negative_after_deductions")
	}
	// R1 前向锚：借出小时 [epoch,epoch+1h) 的结算行=ts∈
	// (epoch+1h,epoch+2h) 唯一行（post 已按 ts 升序且全≤cutoff）。
	lo, hi := epochTS.Add(time.Hour), epochTS.Add(2*time.Hour)
	var r1 *LendingHistoryRow
	for i := range post {
		if post[i].TS.After(lo) && post[i].TS.Before(hi) {
			if r1 != nil {
				return unproven("forward_anchor_absent:non_unique")
			}
			r1 = &post[i]
		}
	}
	if r1 == nil || r1.Amt == nil {
		return unproven("forward_anchor_absent")
	}
	// 首小时赎回扰动前向锚（FIX §3.2⑤——out 流 ts∈(epoch,R1.ts]
	// 本轮 fail-closed；首小时事件回放=collector fast-follow）。
	for _, f := range flows {
		if f.Direction == EarnFlowOut && f.TS.After(epochTS) && !f.TS.After(r1.TS) {
			return unproven("forward_anchor_disturbed_by_redemption")
		}
	}
	// tol=(post行数+流条数+1)×1e-8——各展示值 8dp 截断严格上界
	// （FIX §3.3；1e-8 具名常量=展示量子）。
	tol := new(big.Rat).Mul(
		big.NewRat(int64(recon.RowsSubtracted+len(flows)+1), 1),
		RatMust("0.00000001"))
	diff := new(big.Rat).Sub(pBack, r1.Amt)
	recon.ForwardAnchorTS = r1.TS.UTC()
	recon.ForwardAnchorAmt = new(big.Rat).Set(r1.Amt)
	recon.ClosureDiff = diff
	recon.ClosureTol = tol
	if new(big.Rat).Abs(diff).Cmp(tol) > 0 {
		return unproven(fmt.Sprintf("closure_break:diff=%s>tol=%s",
			RatDecimal(diff, 12), RatDecimal(tol, 12)))
	}
	recon.EpochPrincipalQty = pBack
	recon.PrincipalQtyProven = true
	return recon
}
