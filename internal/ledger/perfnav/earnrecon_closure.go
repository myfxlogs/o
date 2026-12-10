package perfnav

import (
	"fmt"
	"math/big"
	"strings"
	"time"
)

// earnrecon_closure.go —— Earn epoch 本金前向闭环判定+结果类型
// （earnrecon.go 拆出过行闸棘轮）。

// EarnEpochRecon Earn epoch 数量重建结果——collector 以
// InputLeg.EarnRecon 携带，BridgeEntry 透传，input 表 earn_recon
// jsonb 落账（逐腿证据可审计）。
type EarnEpochRecon struct {
	InventoryQty         *big.Rat  // 读时点 amt 原值（未扣前）
	EpochPrincipalQty    *big.Rat  // 纯本金=inventory−Σ全部post行earnings−netPrincipalFlow（首行应计已剔出——accrued 腿单列防双计；nil=本金流未核/未建模）
	PrincipalQtyProven   bool      // false=本金流未核/未建模——EpochPrincipalQty 禁用（CTO 裁定① fail-closed）
	PrincipalUnprovenRsn string    // unproven 原因（空=已证）
	EpochAccruedQty      *big.Rat  // epoch 应计收益数量=首个 post-epoch 行 earnings（单列计一次；nil=无 post-epoch 行无证据）
	PostEpochInterestQty *big.Rat  // Σ 全部 post-epoch 行 earnings=自 inventory 扣除总额
	PostFirstInterestQty *big.Rat  // 首行之后各行 earnings 合计=post-first interest（恒等式第三项）
	FirstPostEpochTS     time.Time // 首个 post-epoch 行 ts（零值=无）
	RowsSubtracted       int       // 实际扣减行数=post-epoch 行总数（含首行）
	NetPrincipalFlowQty  *big.Rat  // 已建模本金流净额（仅派生=Σin−Σout；nil=未建模/零流核验）
	// PrincipalFlows 逐流本金流明细留痕（CTO 五轮——billId/
	// clientId/方向/时点逐流证据随 earn_recon jsonb 落账可审
	// 计；申购时刻≠结算行时刻，流 ts=bill 侧时点）。
	PrincipalFlows []EarnPrincipalFlow
	// InventoryCutoffTS inventory 读取时点/cutoff（CTO 裁定②——
	// 行证据边界：row.ts>cutoff 的结算利息不属于 inventory 读数，
	// 混入=本金系统性低估；forensics 实证 cutoff=06:35:19Z 时
	// 07:02 rows 不得计入）。
	InventoryCutoffTS time.Time
	// LastPreEpochAnchorTS 最后 epoch 前锚点行 ts（ts≤epoch 的
	// 末行——CTO 连续性二轮补强①：head 闸证据面；零值=无锚点
	// →PrincipalQtyProven=false）。
	LastPreEpochAnchorTS time.Time
	// 前向闭环锚留痕（FIX §3.4——随 earn_recon jsonb+hash；
	// unproven 时同样落账自带对拍证据）：
	ForwardAnchorTS  time.Time // R1 行 ts（借出小时 [epoch,epoch+1h) 结算行）
	ForwardAnchorAmt *big.Rat  // R1 行 amt=epoch 余额独立直接量测
	ClosureDiff      *big.Rat  // P_back−R1.Amt（nil=未达闭环判定）
	ClosureTol       *big.Rat  // (post行数+流条数+1)×1e-8 展示截断上界
	// 八轮 FIX2——双步锚链判据+身份绑定留痕（随 earn_recon
	// jsonb+snapshot_hash）：
	Asset      string    // recon 币种=Reconstruct 入参规范形——A1 组绑定/异资产证据闸键
	EpochTS    time.Time // epoch 边界 UTC——official strike 时点绑定闸键（跨日 recon 禁复挂）
	AnchorRho0 *big.Rat  // ρ0=amt(R0)−amt(R₋₁)−earnings(R₋₂)——首小时赎回变体B扰动捕手
	AnchorRho1 *big.Rat  // ρ1=amt(R1)−amt(R0)−earnings(R₋₁)——变体A扰动捕手
	// 集合级本金流扫描证据（CTO 八轮预审①——校验后不得丢：
	// FIX2 等额申购/漏报赎回巧合残余例外的唯一防线=扫描完备
	// 性证据，必须随 earn_recon jsonb+snapshot_hash 落账可审；
	// 声明面（ZeroFlowVerified/逐流明细）与证据锚同存）。
	FlowEvidenceRef  string // 集合级 bill/cashflow 扫描证据锚（窗口/分页/条数）
	ZeroFlowVerified bool   // 声明面——已核 post-epoch 本金流=零（待验输入非 proven）
	EvidenceRef      string // 行证据源标识（例 forensics 文件/端点+拉取时点）
}

// anchorRhoTol 双步锚链残差阈=1e-8——与展示量子同阶
// （FIX2 §1.3：|ρ0|,|ρ1|≤1e-8 链完好；超阈=同源扰动实锤）。
var anchorRhoTol = RatMust("0.00000001")

// pickAnchorTimeWindow 在全行集（升序）中按时间窗取唯一行——
// 窗内≠1 行（0 或 ≥2）返回 nil=锚缺席/不唯一（FIX2 §1.1：
// 按时间窗认行不按下标，非唯一=归属歧义 fail-closed）。
// hiInc=右端点闭区间（R₋₂/R₋₁ 窗右界含 epoch 侧整点行）。
func pickAnchorTimeWindow(rows []LendingHistoryRow, lo, hi time.Time, hiInc bool) *LendingHistoryRow {
	var hit *LendingHistoryRow
	for i := range rows {
		ts := rows[i].TS
		in := ts.After(lo) && (ts.Before(hi) || (hiInc && ts.Equal(hi)))
		if in {
			if hit != nil {
				return nil
			}
			hit = &rows[i]
		}
	}
	return hit
}

// finishPrincipal 本金面收口——连续性闸+流声明闸+双步锚链+
// R1 前向闭环（CTO 六轮+八轮 FIX2 裁定：proven 只能由恒等式
// 对拍产生，ZeroFlowVerified/Flows 从此只是待验声明）：
//   - continuityRsn 非空：覆盖窗缺段/无 post-epoch 行=未证明
//     完整→unproven（优先——结构性证据缺口先于闭环判定）；
//   - declared=false：空流声明（无 zero_verified 无逐流明细）
//     =无声明输入→unproven flow_declaration_absent（FIX2④——
//     本金流完备性无证不得闭环）；
//   - epochTS 非整点（UTC 归一后判）→unproven epoch_not_on_hour；
//   - 双步锚链（FIX2①——epoch 前后各两小时四锚，首小时未申报
//     赎回同源扰动捕手）：R₋₂∈(E−2h,E−1h]、R₋₁∈(E−1h,E]、
//     R0∈(E,E+1h)、R1∈(E+1h,E+2h) 各须唯一行，任一缺席/不唯一
//     →unproven anchor_chain_absent:<锚名>；
//   - ρ0=amt(R0)−amt(R₋₁)−earnings(R₋₂)、ρ1=amt(R1)−amt(R0)
//     −earnings(R₋₁)（相邻借出小时滚入恒等式残差——earnings[i−2]
//     滞后两行滚入 L 的 M3 语义）；|ρ0|∨|ρ1|>1e-8→unproven
//     anchor_chain_disturbed（ρ0/ρ1 留痕入 recon+hash——变体A
//     首小时赎回使 R1 起下移被 ρ1 拍出，变体B 整点→R0 缝内赎回
//     使 R0/R1 同幅下移被 ρ0 拍出）；
//   - out 流 ts∈(epoch,R1.ts]→unproven
//     forward_anchor_disturbed_by_redemption（申报侧赎回扰动
//     前向锚——本轮 fail-closed 不扩票）；
//   - tol=(RowsSubtracted+len(PrincipalFlows)+1)×1e-8；
//     diff=P_back−R1.Amt；|diff|>tol→unproven closure_break；
//   - |diff|≤tol→proven=true，EpochPrincipalQty=P_back。
//
// P_back=inventory−PostEpochInterest−netFlow（netFlow=逐流
// 声明派生净额；声明错由闭环兜底判 unproven）。
//
// 残余例外（FIX2 §1.4 显式例外——代数不可分）：epoch 前两小时
// 内申购+首小时内等额未申报赎回+bill 漏报三者同现时，amt 序列
// 与无事件基线代数全同，ρ 与主闭环均不可分——唯一防线=bill
// 扫描完备性（flow declaration 证据），已在 declared 闸+逐流
// FlowKey 唯一锚承载；全链事件回放扩窗=接线票 deferred。
func finishPrincipal(recon *EarnEpochRecon, netFlow *big.Rat, flows []EarnPrincipalFlow, continuityRsn string, declared bool, all []LendingHistoryRow, epochTS time.Time) *EarnEpochRecon {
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
	// 空流声明=无声明输入（FIX2④）——本金流完备性无证，闭环
	// 不得凭行面自证（声明只是待验输入但缺席=连待验都没有）。
	if !declared {
		return unproven("flow_declaration_absent")
	}
	// epoch 非整点=借出小时边界无定义→闭环无锚（FIX §3.2 前置；
	// FIX2⑤——UTC 归一后判，时区表示不得影响整点语义）。
	epochTS = epochTS.UTC()
	if epochTS.Minute() != 0 || epochTS.Second() != 0 || epochTS.Nanosecond() != 0 {
		return unproven("epoch_not_on_hour")
	}
	// ── 双步锚链（FIX2①）：R₋₂/R₋₁/R0/R1 四锚各须唯一行 ──
	e := epochTS
	rm2 := pickAnchorTimeWindow(all, e.Add(-2*time.Hour), e.Add(-time.Hour), true)
	rm1 := pickAnchorTimeWindow(all, e.Add(-time.Hour), e, true)
	r0 := pickAnchorTimeWindow(all, e, e.Add(time.Hour), false)
	r1 := pickAnchorTimeWindow(all, e.Add(time.Hour), e.Add(2*time.Hour), false)
	var missing []string
	if rm2 == nil {
		missing = append(missing, "rm2")
	}
	if rm1 == nil {
		missing = append(missing, "rm1")
	}
	if r0 == nil {
		missing = append(missing, "r0")
	}
	if r1 == nil {
		missing = append(missing, "r1")
	}
	if len(missing) > 0 {
		return unproven("anchor_chain_absent:" + strings.Join(missing, ","))
	}
	// ρ0/ρ1 相邻借出小时滚入恒等式残差（M3——earnings 滞后两行
	// 滚入 L：amt[i]−amt[i−1]−earnings[i−2]∈[0,1e-8)）。同源扰动
	// （未申报赎回/申购）使相邻窗 amt 同幅跳变→残差破阈实锤；
	// ρ 值无论判定结果都留痕入 recon+hash。
	rho0 := new(big.Rat).Sub(new(big.Rat).Sub(r0.Amt, rm1.Amt), rm2.Earnings)
	rho1 := new(big.Rat).Sub(new(big.Rat).Sub(r1.Amt, r0.Amt), rm1.Earnings)
	recon.AnchorRho0 = rho0
	recon.AnchorRho1 = rho1
	if new(big.Rat).Abs(rho0).Cmp(anchorRhoTol) > 0 ||
		new(big.Rat).Abs(rho1).Cmp(anchorRhoTol) > 0 {
		return unproven(fmt.Sprintf("anchor_chain_disturbed:rho0=%s rho1=%s",
			RatDecimal(rho0, 12), RatDecimal(rho1, 12)))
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
