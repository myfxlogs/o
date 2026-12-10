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

// EarnEpochRecon Earn epoch 数量重建结果——collector 以
// InputLeg.EarnRecon 携带，BridgeEntry 透传，input 表 earn_recon
// jsonb 落账（逐腿证据可审计）。
type EarnEpochRecon struct {
	InventoryQty         *big.Rat  // 读时点 amt 原值（未扣前）
	EpochPrincipalQty    *big.Rat  // 纯本金=inventory−Σ全部post行earnings（首行应计已剔出——accrued 腿单列防双计）
	EpochAccruedQty      *big.Rat  // epoch 应计收益数量=首个 post-epoch 行 earnings（单列计一次；nil=无 post-epoch 行无证据）
	PostEpochInterestQty *big.Rat  // Σ 全部 post-epoch 行 earnings=自 inventory 扣除总额
	PostFirstInterestQty *big.Rat  // 首行之后各行 earnings 合计=post-first interest（恒等式第三项）
	FirstPostEpochTS     time.Time // 首个 post-epoch 行 ts（零值=无）
	RowsSubtracted       int       // 实际扣减行数=post-epoch 行总数（含首行）
	EvidenceRef          string    // 行证据源标识（例 forensics 文件/端点+拉取时点）
}

// ReconstructEarnEpochPrincipal 逐小时行→epoch 数量重建。
// rows 可乱序（API 降序返回）——内部按 TS 升序归一；只取
// ts>epochTS 的行参与判定。返回 nil recon+nil error 当无任何
// post-epoch 行（inventory 即 epoch 数量近似，accrued 无证据
// 留 nil——不猜零）。
func ReconstructEarnEpochPrincipal(inventoryQty *big.Rat, rows []LendingHistoryRow, epochTS time.Time, evidenceRef string) (*EarnEpochRecon, error) {
	if inventoryQty == nil {
		return nil, fmt.Errorf("perfnav: earn recon inventory_qty nil")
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
		// 数量近似；accrued 无行证据=nil 不猜零。
		return &EarnEpochRecon{
			InventoryQty:         new(big.Rat).Set(inventoryQty),
			EpochPrincipalQty:    new(big.Rat).Set(inventoryQty),
			PostEpochInterestQty: new(big.Rat),
			EvidenceRef:          evidenceRef,
		}, nil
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
	recon.EpochPrincipalQty = new(big.Rat).Sub(inventoryQty, recon.PostEpochInterestQty)
	if recon.EpochPrincipalQty.Sign() < 0 {
		return nil, fmt.Errorf("perfnav: earn recon epoch principal 负值 %s（inventory=%s 扣减=%s——行证据与读数矛盾）",
			RatDecimal(recon.EpochPrincipalQty, 18), RatDecimal(inventoryQty, 18),
			RatDecimal(recon.PostEpochInterestQty, 18))
	}
	return recon, nil
}
