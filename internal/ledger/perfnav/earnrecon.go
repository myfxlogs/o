package perfnav

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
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
	CCY string // 币种符号（API ccy 原值——CTO 四轮补①：
	// 行级资产身份必填，混币行/缺 ccy 行不得入重建面）
	TS       time.Time // 结算时点（API ts epoch ms→time）
	Amt      *big.Rat  // 本行结算后 amt（含本次 earnings 滚入）
	Earnings *big.Rat  // 本行结算收益=滚入 amt 的增量
	Rate     *big.Rat  // 本行利率快照（证据面，不参与计算）
}

// EarnFlowDirection 逐流本金流方向（CTO 四轮②裁定——流量须带
// 方向/时点/evidence 逐流结构，禁净额+单 ref 冒充）。
type EarnFlowDirection string

const (
	EarnFlowIn  EarnFlowDirection = "in"  // 申购/充值——amt 净增
	EarnFlowOut EarnFlowDirection = "out" // 赎回/提出——amt 净减
)

// EarnPrincipalFlow 逐流本金流明细——amt 跳变可含 Earn 申购/
// 赎回等本金流（USDT 实证 03:07→04:07 amt 跳变含申购），非纯
// 利息滚入。每流四要素齐备才算证据：asset（=recon 币种）/
// ts（流时点）/direction/qty（本金量正值）/evidence_ref
// （bill/cashflow 行锚）。
type EarnPrincipalFlow struct {
	Asset       string            // 币种（强制= recon asset——异币流显式拒）
	TS          time.Time         // 流发生时点（必填非零）
	Direction   EarnFlowDirection // in|out
	Qty         *big.Rat          // 本金量（asset 数量面，正值）
	EvidenceRef string            // 逐流证据锚（bill/cashflow/amt跳变行）
}

// EarnFlowCheck epoch 后本金流核验（CTO 裁定①+四轮②——逐流
// 结构取代净额+单 ref）：
//   - ZeroFlowVerified=true：已核 post-epoch 本金流=零
//     （FlowEvidenceRef 集合级证据锚必填——bill/cashflow 对拍）；
//   - Flows 非空：逐流明细建模——每流 asset/ts/direction/qty/
//     evidence_ref 齐备；净额仅派生=Σin−Σout，禁手喂净额冒充；
//   - NetPrincipalFlow 可选交叉校验——非 nil 时必须=明细派生
//     净额（不一致=输入矛盾显式拒）；无明细只给净额=不充分
//     证据显式拒（CTO 四轮②：净额+单 ref 不满足）；
//   - 皆无/证据缺=未核/未建模→EpochPrincipalQty=nil 禁输出
//     精确值（PrincipalQtyProven=false——fail-closed）。
type EarnFlowCheck struct {
	ZeroFlowVerified bool
	Flows            []EarnPrincipalFlow // 逐流本金流明细（带方向/时点/evidence）
	NetPrincipalFlow *big.Rat            // 可选交叉校验——须=Σ派生净额
	FlowEvidenceRef  string              // 零流核验集合级证据锚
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
	EvidenceRef          string // 行证据源标识（例 forensics 文件/端点+拉取时点）
}

// ReconstructEarnEpochPrincipal 逐小时行→epoch 数量重建。
// rows 可乱序（API 降序返回）——内部按 TS 升序归一；只取
// epochTS<ts<=inventoryTS 的行参与判定。
//
// inventoryTS=inventory 读取时点/cutoff（CTO 裁定②——必填
// 证据锚：forensics 实证 inventory cutoff=06:35:19Z 而拉取
// 含 07:02 rows，直传会把读数后结算利息误扣→本金系统性低
// 估）。零值=无 cutoff 不得计算精确本金→显式拒；row.ts>
// cutoff=越界行→显式拒（fail-closed——collector 须先按
// cutoff 过滤并留机器可读过滤证据，禁静默混用）。
//
// 连续性/完整性判据（CTO 裁定②+补证+二轮补强——结算时刻漂移，
// 实证相邻间隔 54.4–66.6min/median≈60min，禁整点/严格 60min）：
// 覆盖窗=pre-epoch 锚点→post rows→inventory cutoff 全链——
//   - 无 post-epoch 行=未证明完整→unproven；
//   - 无 pre-epoch 锚点行（ts≤epoch 末行缺席）=epoch 边界无证
//     →unproven（首个 post 行可能是迟到行被误当 epoch 应计）；
//   - head 闸：first_post−last_pre 不得超阈——epoch 后前几行缺
//     失时首个实为迟到行，漏扣前序滚入；
//   - mid 闸：相邻 post 间隔不得超阈；tail 闸：cutoff−末行不得
//     超阈（应结算行缺席不可与真无结算分）。
//
// 阈值=90min 硬上限 fail-closed（CTO 二轮补强②——禁用同窗口
// median 自适应：系统性隔行缺失会把 median 推至 ~120min 自我
// 放宽；阈值必须独立于嫌疑窗口，90min 为当前实证 cadence 硬界）。
//
// 行证据边界（CTO 四轮补①）：asset=目标币种必填——每行 CCY
// 强制一致（异币混行/缺 ccy 行=输入污染显式拒）；同 ts 重复
// 行=分页重叠双扣险→fail-closed 显式拒；evidenceRef 必填
// （行证据源锚缺席不得重建）。
func ReconstructEarnEpochPrincipal(inventoryQty *big.Rat, inventoryTS time.Time, rows []LendingHistoryRow, epochTS time.Time, asset, evidenceRef string, flow EarnFlowCheck) (*EarnEpochRecon, error) {
	if inventoryQty == nil {
		return nil, fmt.Errorf("perfnav: earn recon inventory_qty nil")
	}
	if inventoryTS.IsZero() {
		return nil, fmt.Errorf("perfnav: earn recon inventory cutoff 缺席——无 cutoff 不得计算精确本金")
	}
	asset = strings.ToUpper(strings.TrimSpace(asset))
	if asset == "" {
		return nil, fmt.Errorf("perfnav: earn recon asset 缺席——币种一致性闸无靶不得重建")
	}
	if strings.TrimSpace(evidenceRef) == "" {
		return nil, fmt.Errorf("perfnav: earn recon evidence_ref 缺席——行证据源锚必填")
	}
	// 本金流逐流明细核验（CTO 四轮②+六轮——净额仅派生，逐流
	// asset/ts/direction/qty/evidence_ref 齐备+流窗 (epoch,cutoff]
	// +evidence_ref 唯一才算证据）。
	netFlow, canonFlows, flowProven, err := resolveEarnFlows(flow, asset, epochTS, inventoryTS)
	if err != nil {
		return nil, err
	}
	sorted := make([]LendingHistoryRow, 0, len(rows))
	for _, r := range rows {
		if r.TS.IsZero() {
			return nil, fmt.Errorf("perfnav: earn recon row ts zero")
		}
		if r.Earnings == nil {
			return nil, fmt.Errorf("perfnav: earn recon row %s earnings nil", r.TS.UTC().Format(time.RFC3339))
		}
		if r.TS.After(inventoryTS) {
			return nil, fmt.Errorf("perfnav: earn recon row %s 越界 inventory_cutoff %s——collector 须先按 cutoff 过滤并留证据，禁静默混用",
				r.TS.UTC().Format(time.RFC3339), inventoryTS.UTC().Format(time.RFC3339))
		}
		rowAsset := strings.ToUpper(strings.TrimSpace(r.CCY))
		if rowAsset == "" {
			return nil, fmt.Errorf("perfnav: earn recon row %s ccy 缺席——行级资产身份必填",
				r.TS.UTC().Format(time.RFC3339))
		}
		if rowAsset != asset {
			return nil, fmt.Errorf("perfnav: earn recon row %s ccy=%s 与 asset=%s 不一致——异币混行显式拒",
				r.TS.UTC().Format(time.RFC3339), r.CCY, asset)
		}
		sorted = append(sorted, r)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].TS.Before(sorted[j].TS) })
	// 同 ts 重复行=分页重叠双扣险（earnings 会被重复扣出本金）
	// ——fail-closed 显式拒，collector 须去重留证据。
	for i := 1; i < len(sorted); i++ {
		if sorted[i].TS.Equal(sorted[i-1].TS) {
			return nil, fmt.Errorf("perfnav: earn recon row %s 重复 ts——分页重叠双扣险显式拒",
				sorted[i].TS.UTC().Format(time.RFC3339))
		}
	}

	var pre, post []LendingHistoryRow
	for _, r := range sorted {
		if r.TS.After(epochTS) {
			post = append(post, r)
		} else {
			pre = append(pre, r)
		}
	}
	contRsn := continuityGapReason(pre, post, inventoryTS)
	if len(post) == 0 {
		// 无 post-epoch 结算行——无滚入证据，inventory 即 epoch
		// 数量近似；accrued 无行证据=nil 不猜零；连续性未证明
		// →PrincipalQtyProven=false（API 缺段与真无结算不可分）。
		recon := &EarnEpochRecon{
			InventoryQty:         new(big.Rat).Set(inventoryQty),
			PostEpochInterestQty: new(big.Rat),
			PostFirstInterestQty: new(big.Rat),
			InventoryCutoffTS:    inventoryTS,
			EvidenceRef:          evidenceRef,
		}
		setPreAnchor(recon, pre)
		return finishPrincipal(recon, netFlow, flowProven, canonFlows, contRsn), nil
	}

	recon := &EarnEpochRecon{
		InventoryQty:         new(big.Rat).Set(inventoryQty),
		PostEpochInterestQty: new(big.Rat),
		PostFirstInterestQty: new(big.Rat),
		FirstPostEpochTS:     post[0].TS,
		InventoryCutoffTS:    inventoryTS,
		EvidenceRef:          evidenceRef,
	}
	setPreAnchor(recon, pre)
	// 首行=epoch 前最后一小时应计——单列 epoch 应计计一次，
	// 但它是滚入 amt 的增量：本金面须整笔剔出（含首行）防与
	// accrued 腿双计（CTO 驳回返工口径）。
	// head 边界未证（无 pre 锚点/head_gap）时首行可能是迟到
	// 行——其 earnings 非 epoch 边界应计，不得误充 accrued 证
	// 据面（CTO 二轮补强回归①）。
	if contRsn != "no_pre_epoch_anchor" && !strings.HasPrefix(contRsn, "head_gap_") {
		recon.EpochAccruedQty = new(big.Rat).Set(post[0].Earnings)
	}
	for i, r := range post {
		recon.PostEpochInterestQty.Add(recon.PostEpochInterestQty, r.Earnings)
		if i > 0 {
			recon.PostFirstInterestQty.Add(recon.PostFirstInterestQty, r.Earnings)
		}
		recon.RowsSubtracted++
	}
	return finishPrincipal(recon, netFlow, flowProven, canonFlows, contRsn), nil
}

// finishPrincipal 本金面收口——连续性+流量双闸（CTO 裁定①②+四轮②）：
//   - continuityRsn 非空：覆盖窗缺段/无 post-epoch 行=未证明
//     完整→unproven（优先——结构性证据缺口先于流量判定）；
//   - netFlow 非 nil：逐流明细派生净流入额外扣除（申购正/
//     赎回负——inventory 含 post-epoch 本金流必须剔出）；
//   - flowProven=零流核验（净流=0 直接扣息后值）；
//   - 皆无：unproven——EpochPrincipalQty=nil+PrincipalQtyProven
//     =false+显式原因，禁输出精确值（fail-closed）。
//
// 负值复核在建模扣除后统一执行。
func finishPrincipal(recon *EarnEpochRecon, netFlow *big.Rat, flowProven bool, flows []EarnPrincipalFlow, continuityRsn string) *EarnEpochRecon {
	recon.NetPrincipalFlowQty = cloneRat(netFlow)
	recon.PrincipalFlows = flows
	if continuityRsn != "" {
		recon.EpochPrincipalQty = nil
		recon.PrincipalQtyProven = false
		recon.PrincipalUnprovenRsn = "post_epoch_continuity_unproven:" + continuityRsn
		return recon
	}
	if !flowProven {
		// 未核/未建模/无证据锚——禁输出精确本金（fail-closed）。
		recon.EpochPrincipalQty = nil
		recon.PrincipalQtyProven = false
		recon.PrincipalUnprovenRsn = "post_epoch_principal_flow_unverified_or_unmodeled"
		return recon
	}
	if netFlow != nil {
		recon.EpochPrincipalQty = new(big.Rat).Sub(
			new(big.Rat).Sub(recon.InventoryQty, recon.PostEpochInterestQty),
			netFlow)
	} else {
		recon.EpochPrincipalQty = new(big.Rat).Sub(recon.InventoryQty, recon.PostEpochInterestQty)
	}
	recon.PrincipalQtyProven = true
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
