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
// 语义（COS FIX.md M1–M5 实证模型——三个都叫 amt 不是一回事）：
//   - inventory amt=/finance/savings/balance 余额=L+pendingAmt；
//   - 行 amt=该行**借出小时** [H,H+1h) 内已借出额 L（不含
//     pending、不含本行利息）；行 ts≈小时末后 0.3–10.7min，
//     描述刚结束的借出小时；
//   - 行 earnings=该小时利息 8 位小数展示值，结算时刻入
//     pending、下一整点撮合才滚入 L——故它出现在**两行之后**
//     的 amt 里（amt[i]−amt[i−1]−earnings[i−2]∈[0,1e-8)）；
//   - epoch 后首行（借出小时 [epoch−1h,epoch) 的结算行，
//     ts∈(epoch,epoch+1h)）承载 epoch 前最后一小时应计=
//     epoch 应计收益，**单列 accrued 计一次**；
//   - 纯本金 P_back=inventory−Σ{行:epoch<ts≤cutoff}earnings
//     −Σ{流:epoch<ts≤cutoff}带符号qty（申购 in 减/赎回 out
//     加回——inventory 含 post-epoch 本金流必须剔出）；
//   - 闭环不变量（CTO 六轮裁定——proven 只能由对拍产生，
//     非声明）：R1=借出小时 [epoch,epoch+1h) 的结算行
//     （ts∈(epoch+1h,epoch+2h)），其 amt=epoch 整点撮合后全
//     部余额=epoch 余额独立直接量测；|P_back−amt(R1)|≤tol
//     ⟺ proven=true，tol=(post行数+流条数+1)×1e-8（各展示
//     值 8dp 截断严格上界）。R1 缺席/不唯一/out 流扰动锚
//     =(epoch,R1.ts]→unproven；epoch 非整点→unproven。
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
	TS  time.Time // 结算时点（API ts epoch ms→time；入参序不定，函数自排序）
	Amt *big.Rat  // 该行借出小时 [H,H+1h) 内已借出额 L（M3——
	// 不含 pending/本行利息；R1 行 amt=前向闭环锚必填非 nil）
	Earnings *big.Rat // 本行结算收益=8dp 展示值，结算时刻入 pending、
	// 下一整点撮合滚入 L——本金扣减按结算 ts 入窗
	Rate *big.Rat // 本行利率快照（证据面，不参与计算）
}

// EarnFlowDirection 逐流本金流方向（CTO 四轮②裁定——流量须带
// 方向/时点/evidence 逐流结构，禁净额+单 ref 冒充）。
type EarnFlowDirection string

const (
	EarnFlowIn  EarnFlowDirection = "in"  // 申购/充值——amt 净增
	EarnFlowOut EarnFlowDirection = "out" // 赎回/提出——amt 净减
)

// EarnPrincipalFlow 逐流本金流明细——amt 跳变可含 Earn 申购/
// 赎回等本金流（USDT 实证 04:07 行 amt 跳变含申购 118.90425409）。
// 逐流要素：asset（=recon 币种）/ts（bill 时点——申购 bill ts
// ≠lending 行结算 ts，M4）/direction（collector 按 bill 类型
// 派生：type75 申购=in、type76 赎回=out；type130/131 划转腿
// 禁传）/qty（本金量正值）/FlowKey（venue 原生经济键=Earn 侧
// 腿 bill_id 规范形——唯一性锚防分页双扣；EvidenceRef 退为
// 说明文本非唯一锚）。
type EarnPrincipalFlow struct {
	Asset       string            // 币种（强制= recon asset——异币流显式拒）
	TS          time.Time         // 流发生时点=bill ts（必填非零，落 (epoch,cutoff] 窗）
	Direction   EarnFlowDirection // in|out
	Qty         *big.Rat          // 本金量（asset 数量面，正值）
	FlowKey     string            // venue 原生经济键（bill_id 规范形）——必填唯一
	EvidenceRef string            // 说明文本（bill/cashflow 出处——非唯一锚）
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
//   - FlowEvidenceRef **两种情形都必填**（FIX §3.5——集合级
//     扫描证据：窗口/分页/条数；零流与有流同要求）；
//   - 皆无/证据缺=未核/未建模→声明面不成立；但 proven 与否
//     由 R1 闭环裁决（FIX §3.2——声明只是待验输入，闭环对得
//     上才 proven，对不上一律 unproven 不看声明）。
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
	// 前向闭环锚留痕（FIX §3.4——随 earn_recon jsonb+hash；
	// unproven 时同样落账自带对拍证据）：
	ForwardAnchorTS  time.Time // R1 行 ts（借出小时 [epoch,epoch+1h) 结算行）
	ForwardAnchorAmt *big.Rat  // R1 行 amt=epoch 余额独立直接量测
	ClosureDiff      *big.Rat  // P_back−R1.Amt（nil=未达闭环判定）
	ClosureTol       *big.Rat  // (post行数+流条数+1)×1e-8 展示截断上界
	EvidenceRef      string    // 行证据源标识（例 forensics 文件/端点+拉取时点）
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
	// 本金流逐流明细核验（CTO 四轮②+六轮+FIX §3.5——净额仅派生，
	// 逐流 asset/ts/direction/qty/flow_key 齐备+流窗 (epoch,cutoff]
	// +flow_key 唯一+集合级 FlowEvidenceRef 才算声明输入；proven
	// 由下方 R1 闭环裁决）。
	netFlow, canonFlows, _, err := resolveEarnFlows(flow, asset, epochTS, inventoryTS)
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
		if r.Earnings.Sign() < 0 {
			return nil, fmt.Errorf("perfnav: earn recon row %s earnings=%s 负值——展示收益恒非负，负值=输入污染显式拒",
				r.TS.UTC().Format(time.RFC3339), RatDecimal(r.Earnings, 8))
		}
		if r.Amt == nil {
			return nil, fmt.Errorf("perfnav: earn recon row %s amt nil——R1 前向锚参与闭环计算，缺 amt 不得重建",
				r.TS.UTC().Format(time.RFC3339))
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
	// R0=借出小时 [epoch−1h,epoch) 的结算行——ts∈(epoch,epoch+1h)
	// 唯一行（FIX §3.2——按时间窗认行不按下标；≠1 行=应计归属
	// 歧义不置 accrued 证据面）。
	var r0 *LendingHistoryRow
	for i := range post {
		if post[i].TS.Before(epochTS.Add(time.Hour)) {
			if r0 != nil {
				r0 = nil // 多行同窗=应计归属歧义
				break
			}
			r0 = &post[i]
		} else {
			break // post 升序——出窗即止
		}
	}
	if len(post) == 0 {
		// 无 post-epoch 结算行——无滚入证据，inventory 即 epoch
		// 数量近似；accrued 无行证据=nil 不猜零；连续性未证明
		// →PrincipalQtyProven=false（API 缺段与真无结算不可分）。
		recon := &EarnEpochRecon{
			InventoryQty:         new(big.Rat).Set(inventoryQty),
			PostEpochInterestQty: new(big.Rat),
			PostFirstInterestQty: new(big.Rat),
			InventoryCutoffTS:    inventoryTS.UTC(),
			EvidenceRef:          evidenceRef,
		}
		setPreAnchor(recon, pre)
		return finishPrincipal(recon, netFlow, canonFlows, contRsn, post, epochTS), nil
	}

	recon := &EarnEpochRecon{
		InventoryQty:         new(big.Rat).Set(inventoryQty),
		PostEpochInterestQty: new(big.Rat),
		PostFirstInterestQty: new(big.Rat),
		FirstPostEpochTS:     post[0].TS.UTC(),
		InventoryCutoffTS:    inventoryTS.UTC(),
		EvidenceRef:          evidenceRef,
	}
	setPreAnchor(recon, pre)
	// R0 行=epoch 前最后一小时应计——单列 epoch 应计计一次；
	// head 边界未证（无 pre 锚点/head_gap）时首行可能是迟到
	// 行——其 earnings 非 epoch 边界应计，不得误充 accrued 证
	// 据面（CTO 二轮补强回归①）。R0 按 (epoch,epoch+1h) 时间
	// 窗认行——窗内≠1 行=归属歧义 accrued=nil 不猜。
	if r0 != nil && contRsn != "no_pre_epoch_anchor" && !strings.HasPrefix(contRsn, "head_gap_") {
		recon.EpochAccruedQty = new(big.Rat).Set(r0.Earnings)
	}
	for i, r := range post {
		recon.PostEpochInterestQty.Add(recon.PostEpochInterestQty, r.Earnings)
		if i > 0 {
			recon.PostFirstInterestQty.Add(recon.PostFirstInterestQty, r.Earnings)
		}
		recon.RowsSubtracted++
	}
	return finishPrincipal(recon, netFlow, canonFlows, contRsn, post, epochTS), nil
}
