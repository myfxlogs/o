package perfnav

import (
	"fmt"
	"math/big"
	"sort"
	"time"
)

// earnrecon.go —— Earn epoch 数量重建（COS 补证 CN-014，
// 2026-12-10 07:11Z forensics）：OKX 认证只读端点
// GET /api/v5/finance/savings/lending-history 返逐小时结算行
// {ccy,amt,earnings,rate,ts}（原始回包沉淀
// share/forensics/okx_savings_lending_history_20261210T0711Z.json）。
//
// 语义（结算周期非文档明文——按行证据显式承载，禁注释猜/禁
// raw 累计 earnings 直加；CTO 驳回返工钉死式）：
//   - amt 为滚动本金面，逐小时结算的 earnings 滚入 amt；
//   - epoch 后首行承载 epoch 前最后一小时应计=epoch 应计收益，
//     **单列 accrued 计一次**（SrcEarnAccrual 腿面），不入本金；
//   - 纯本金=inventory−Σ**全部** post-epoch 行 earnings（含首行
//     ——首行 earnings 虽归 epoch 应计，但它是滚入 amt 的增量，
//     本金面必须整笔剔出，否则本金混入应计与 accrued 腿双计）；
//   - 恒等式：inventory = principal + accrued + post-first
//     interest（post-first=首行之后各行 earnings 合计）；
//   - epoch 前行（ts≤epoch）的 earnings 滚入发生在 epoch 前，
//     本就属 epoch 数量，不参与扣减。
//
// 实证锚（okx_residual_bridge_calc_20261210.json 逐行重算）：
//   DOGE inventory=295.40620018 − 全 post 扣 0.00007448
//     =纯本金 295.40612570；accrued=首行 0.00001146；
//     post-first=0.00006302；
//   FIL inventory=0.60644117 − 全 post 扣 0.00000151
//     =纯本金 0.60643966；accrued=2.2E-7；post-first=0.00000129。
//   bridge 总额 25.4912979 不变前提=principal+accrued 各计一次。

// LendingHistoryRow lending-history 逐小时结算行（API 原值——
// amt/earnings/rate 为十进制串语义，本包一律 *big.Rat 精确）。
type LendingHistoryRow struct {
	TS       time.Time // 结算时点（API ts epoch ms→time）
	Amt      *big.Rat  // 本行结算后 amt（含本次 earnings 滚入）
	Earnings *big.Rat  // 本行结算收益=滚入 amt 的增量
	Rate     *big.Rat  // 本行利率快照（证据面，不参与计算）
}

// EarnFlowCheck epoch 后本金流核验（CTO 裁定①——amt 跳变可含
// Earn 申购/赎回等本金流，非纯利息滚入：USDT 实证 03:07→04:07
// amt 跳变含 118.90425409 Earn 申购）。collector 契约：
//   - ZeroFlowVerified=true：已核 post-epoch 本金流=零
//     （fin_venue_bill/fin_cashflow 对拍证据，FlowEvidenceRef
//     必填锚）；
//   - NetPrincipalFlow 非 nil：已核本金流净额按带方向/evidence
//     建模（申购/充值正、赎回/提出负）——从 inventory 额外扣除；
//   - 二者皆无=未核/未建模→EpochPrincipalQty=nil 禁输出精确值
//     （PrincipalQtyProven=false——按腿必需性走 unproven/
//     rejected_incomplete，不得静默出近似当精确）。
type EarnFlowCheck struct {
	ZeroFlowVerified bool
	NetPrincipalFlow *big.Rat // 净流入 amt 的本金量（正=申购入金）
	FlowEvidenceRef  string   // 流量核验证据锚（bill/cashflow 对拍）
}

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
	NetPrincipalFlowQty  *big.Rat  // 已建模本金流净额（nil=未建模/零流核验）
	EvidenceRef          string    // 行证据源标识（例 forensics 文件/端点+拉取时点）
}

// ReconstructEarnEpochPrincipal 逐小时行→epoch 数量重建。
// rows 可乱序（API 降序返回）——内部按 TS 升序归一；只取
// ts>epochTS 的行参与判定。返回 nil recon+nil error 当无任何
// post-epoch 行（inventory 即 epoch 数量近似，accrued 无证据
// 留 nil——不猜零）。
func ReconstructEarnEpochPrincipal(inventoryQty *big.Rat, rows []LendingHistoryRow, epochTS time.Time, evidenceRef string, flow EarnFlowCheck) (*EarnEpochRecon, error) {
	if inventoryQty == nil {
		return nil, fmt.Errorf("perfnav: earn recon inventory_qty nil")
	}
	// 本金流建模一致性：ZeroFlowVerified 与 NetPrincipalFlow 互斥
	// 声明——同给非零流=输入矛盾显式拒。
	if flow.ZeroFlowVerified && flow.NetPrincipalFlow != nil && flow.NetPrincipalFlow.Sign() != 0 {
		return nil, fmt.Errorf("perfnav: earn recon flow 矛盾——zero_verified 与 net_principal_flow=%s 并存",
			RatDecimal(flow.NetPrincipalFlow, 18))
	}
	sorted := make([]LendingHistoryRow, 0, len(rows))
	for _, r := range rows {
		if r.TS.IsZero() {
			return nil, fmt.Errorf("perfnav: earn recon row ts zero")
		}
		if r.Earnings == nil {
			return nil, fmt.Errorf("perfnav: earn recon row %s earnings nil", r.TS.UTC().Format(time.RFC3339))
		}
		sorted = append(sorted, r)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].TS.Before(sorted[j].TS) })

	var post []LendingHistoryRow
	for _, r := range sorted {
		if r.TS.After(epochTS) {
			post = append(post, r)
		}
	}
	if len(post) == 0 {
		// 无 post-epoch 结算行——无滚入证据，inventory 即 epoch
		// 数量近似；accrued 无行证据=nil 不猜零。本金仍须过
		// 流量闸（post-epoch 申赎不产生结算行也会污染 amt）。
		recon := &EarnEpochRecon{
			InventoryQty:         new(big.Rat).Set(inventoryQty),
			PostEpochInterestQty: new(big.Rat),
			PostFirstInterestQty: new(big.Rat),
			EvidenceRef:          evidenceRef,
		}
		return finishPrincipal(recon, flow), nil
	}

	recon := &EarnEpochRecon{
		InventoryQty:         new(big.Rat).Set(inventoryQty),
		PostEpochInterestQty: new(big.Rat),
		PostFirstInterestQty: new(big.Rat),
		FirstPostEpochTS:     post[0].TS,
		EvidenceRef:          evidenceRef,
	}
	// 首行=epoch 前最后一小时应计——单列 epoch 应计计一次，
	// 但它是滚入 amt 的增量：本金面须整笔剔出（含首行）防与
	// accrued 腿双计（CTO 驳回返工口径）。
	recon.EpochAccruedQty = new(big.Rat).Set(post[0].Earnings)
	for i, r := range post {
		recon.PostEpochInterestQty.Add(recon.PostEpochInterestQty, r.Earnings)
		if i > 0 {
			recon.PostFirstInterestQty.Add(recon.PostFirstInterestQty, r.Earnings)
		}
		recon.RowsSubtracted++
	}
	return finishPrincipal(recon, flow), nil
}

// finishPrincipal 本金面收口——流量闸裁定（CTO 裁定①）：
//   - NetPrincipalFlow 非 nil：已建模净流入额外扣除（申购正/
//     赎回负——inventory 含 post-epoch 本金流必须剔出）；
//   - ZeroFlowVerified：净流=0 直接扣息后值；
//   - 皆无：unproven——EpochPrincipalQty=nil+PrincipalQtyProven
//     =false+显式原因，禁输出精确值（fail-closed）。
//
// 负值复核在建模扣除后统一执行。
func finishPrincipal(recon *EarnEpochRecon, flow EarnFlowCheck) *EarnEpochRecon {
	recon.NetPrincipalFlowQty = cloneRat(flow.NetPrincipalFlow)
	flowProven := flow.FlowEvidenceRef != "" &&
		(flow.ZeroFlowVerified || flow.NetPrincipalFlow != nil)
	switch {
	case !flowProven:
		// 未核/未建模/无证据锚——禁输出精确本金（fail-closed）。
		recon.EpochPrincipalQty = nil
		recon.PrincipalQtyProven = false
		recon.PrincipalUnprovenRsn = "post_epoch_principal_flow_unverified_or_unmodeled"
		return recon
	case flow.NetPrincipalFlow != nil:
		recon.EpochPrincipalQty = new(big.Rat).Sub(
			new(big.Rat).Sub(recon.InventoryQty, recon.PostEpochInterestQty),
			flow.NetPrincipalFlow)
		recon.PrincipalQtyProven = true
	default:
		recon.EpochPrincipalQty = new(big.Rat).Sub(recon.InventoryQty, recon.PostEpochInterestQty)
		recon.PrincipalQtyProven = true
	}
	if recon.EpochPrincipalQty.Sign() < 0 {
		// 负值=行证据/流量建模与读数矛盾——降级 unproven 不出错
		// （recon 本身是证据面，负值精确值比无值更误导）。
		recon.EpochPrincipalQty = nil
		recon.PrincipalQtyProven = false
		recon.PrincipalUnprovenRsn = "epoch_principal_negative_after_deductions"
		return recon
	}
	return recon
}
