// Package perfnav —— O-99995 performance NAV ledger / unitization。
//
// 三分层钉死（nav_design_exchange_reference_v2）：
//
//	official performance NAV = 份额净值（财富业绩）——本包权威面；
//	risk_adjusted_equity   = 保证金/可开仓能力（OKX adjEq 等 venue
//	  原生口径，只属风险面——永不冒充 performance NAV）；
//	deployed_capital       = 策略占用资本——三者禁止混用。
//
// 本包只产计算与落账件——venue/scope 输入接线等 O-99980 capital
// scope SSOT（消费面接线禁提前）。numeric/decimal 全谱——big.Rat
// 权威计算，NUMERIC(38,18) 入库，float 禁入权威径（验收⑦）。
package perfnav

import (
	"math/big"
	"time"
)

// ScopeState 资本范围四态（O-99980 SSOT 值域承接——active 计入，
// retired/excluded/pending 只列示不计入）。
type ScopeState string

const (
	ScopeActive   ScopeState = "active"
	ScopeRetired  ScopeState = "retired"
	ScopeExcluded ScopeState = "excluded"
	ScopePending  ScopeState = "pending"
)

// ValuationModel 估值模型——notional_shadow=DCD/结构性持仓名义本金
// 近似（venue 无 mark 时显式标记，验收⑥）。
type ValuationModel string

const (
	ValSpotMark       ValuationModel = "spot_mark"
	ValVenueEq        ValuationModel = "venue_eq"
	ValOptionModel    ValuationModel = "option_model"
	ValNotionalShadow ValuationModel = "notional_shadow"
)

// Confidence 估值置信度——low/notional_shadow 腿计入
// unresolved_valuation_value（占位必须显式缺）。
type Confidence string

const (
	ConfHigh   Confidence = "high"
	ConfMedium Confidence = "medium"
	ConfLow    Confidence = "low"
)

// SourceType 输入腿来源。
type SourceType string

const (
	SrcVenueAPI    SourceType = "venue_api"
	SrcLedger      SourceType = "ledger"
	SrcManualOwner SourceType = "manual_owner"
	SrcValuation   SourceType = "valuation_model"
	// SrcEarnAccrual=Earn savings 应计收益腿——与本金 amt 分列
	// （KB earn-accrual-vs-venue-read-residual：earnings 是应计/
	// 累计字段，盲加或忽略都错，须显式 accrual 口径）；pendingAmt
	// 永不单列腿（已含于 amt——earn-amt-pending-doublecount 双计禁令）。
	SrcEarnAccrual SourceType = "earn_accrual"
)

// FlowType 资金流三分（owner_intervention_adjustment=owner 手动交易
// 盈亏——进总财富但供 machine edge 归因剔除）。
type FlowType string

const (
	FlowSubscription FlowType = "subscription"
	FlowRedemption   FlowType = "redemption"
	FlowOwnerAdjust  FlowType = "owner_intervention_adjustment"
)

// StrikeState strike 三态——rejected_incomplete=缺 active 必需腿，
// 不写 official 值（value 列 NULL+missing_legs 审计）。
type StrikeState string

const (
	StrikeOfficial           StrikeState = "official"
	StrikeShadow             StrikeState = "shadow"
	StrikeRejectedIncomplete StrikeState = "rejected_incomplete"
)

// EnumerationBasis 输入枚举依据（COS 补证②转达 2026-12-10——
// 生产反枚举实证 ledger 消费面盲区链双向失真：NFT funding 同额
// deposit 机器漏消费；DOGE/ETH/FIL/AVAX/COMP native_baseline 与
// O-33206 rebase 对销→账本面≈0 而 venue 仍有；BTT/SHIB 反向=
// 账本 funding 有 2025 残差而 venue 未见。qtywatch ReconSets 自
// 2026-12-08 17:18Z 起每拍 permission denied——roster heartbeat
// 只证进程活不证扫描成功）。硬口径：official NAV 不得复用这条
// 盲区链——枚举权威=venue/account/asset 直读全量向量；ledger 派生
// 腿（SrcLedger）只作对账提示不作枚举基。official strike 未声明
// EnumVenueDirect=输入不完备→rejected_incomplete；shadow/intraday
// 探索面不受此闸。
type EnumerationBasis string

const (
	EnumVenueDirect EnumerationBasis = "venue_direct" // venue 直读全量枚举——official 唯一合法基
	EnumLedgerChain EnumerationBasis = "ledger_chain" // 盲区链枚举——禁 official
	// EnumOwnerDirective 业主指令种子基——epoch 种子 shadow
	// strike 的真值枚举基（CTO 裁定——种子向量=业主口径
	// 12354.2889@1.0 非 venue/account/asset 全量直读枚举，
	// 假标 venue_direct=假证据；shadow 种子不得过 official
	// 枚举基闸）。
	EnumOwnerDirective EnumerationBasis = "owner_directive"
	EnumUnspecified    EnumerationBasis = "" // 未声明——official 视同不完备
)

// CapitalClass 资本归属分类（COS 裁定 ops_event#102063——official
// capital truth 禁一数兼任冲突口径）：residual 正资产计
// owner_total_assets 但标 residual_nondeployable/
// illiquid_or_dust 不进 managed_deployable_capital；估值不
// 确定性走 unresolved_valuation detail 不静默置零。空值=deployable
// （标准可部署腿缺省）。
type CapitalClass string

const (
	CapDeployable        CapitalClass = "deployable"             // 标准可部署（缺省）
	CapResidualNondeploy CapitalClass = "residual_nondeployable" // residual 正资产——owner_total 计/deployable 不计
	CapIlliquidDust      CapitalClass = "illiquid_or_dust"       // 尘/非流动——同上
)

// NetRole 对冲组净额角色——net_group 内 aggregate 在则 component
// 不计费（DCD 450×3 与 aggregate 1350 不重复计，验收⑥）；
// standalone=无组独立腿。
type NetRole string

const (
	NetAggregate  NetRole = "aggregate"
	NetComponent  NetRole = "component"
	NetStandalone NetRole = "standalone"
)

// InputLeg NAV 输入明细腿——asset/liability 分向量（负债不伪装成
// 负资产数量混入资产腿，spec③）。腿集=venue/account/asset 全量
// 向量——不得只消费 ledger FundCcy 或既有四资产向量（COS 补证：
// residual/custody NFT/DOGE/ETH/FIL 等约 25.23 USD 曾静默缺席）。
// residual/custody 三选一强制：计资产向量/计负债扣减向量/显式进
// unresolved_valuation_value 附原因——禁快照静默消失（spec 补证②）。
type InputLeg struct {
	Venue        string
	AccountID    string
	Asset        string
	AssetQty     *big.Rat // 资产数量（可为负=净空头敞口——venue eq 口径）
	LiabilityQty *big.Rat // 负债数量（partner payable/借贷/应计——显式列示）
	PriceUSD     *big.Rat // nil=未定价（active 腿=nil→rejected_incomplete）
	SourceType   SourceType
	SourceTS     time.Time // 腿事实时点——epoch 前已存在判读锚（residual bridge）
	// PreEpochExists epoch 前已存在三态声明（COS 补证④ residual
	// bridge）：nil=未声明/未知——collector 经流量史/首见证据判定
	// 后显式置位；读时点晚于 epoch 不得反推「不存在」（禁猜）。
	PreEpochExists *bool
	ScopeState     ScopeState
	ValuationModel ValuationModel
	Confidence     Confidence
	NetGroup       string // 对冲/结构组键（空=独立腿）
	NetRole        NetRole
	// LegKey 稳定可重放腿身份（CTO 裁定——唯一键缺腿根修：
	// 同 venue/account/asset/source_type 多腿（DCD 450×3 component
	// +1350 aggregate）仅靠本键区分）。优先 position_ref/ordId/
	// product_id 源生键；无源生键用稳定语义键 cash/earn_principal/
	// earn_accrual；禁随机值/evidence 冒充。component/aggregate
	// 必填非空（Assemble 闸⑤同型校验→rejected_incomplete）。
	LegKey string
	// CapitalClass 资本归属分类（COS#102063）——deployable 缺省；
	// residual_nondeployable/illiquid_or_dust 腿计 owner_total
	// 不进 managed_deployable（residual/custody 显式桥接面）。
	CapitalClass CapitalClass
	// ScopeDeployable scope 级可部署资格（CTO 裁定——
	// fin_capital_scope.include_in_deployable_capital 解析值，
	// collector 按腿 venue:account→scope SSOT 行填充）。managed_
	// deployable=active∧scope开∧capital_class=deployable 三重相交；
	// scope 级 false/未声明（零值）=不进 deployable 仍计 owner_
	// total——fail-closed：资格不显式不当可部署。
	ScopeDeployable bool
	// PriceSource 估值价格源标识（spec bridge 逐行要素——例
	// "okx_public_1h_close:2026-12-09T23:00Z"；空=未声明不猜）。
	PriceSource string
	// PostEpochFlow epoch 后 bill/cashflow 有无该资产流量——
	// nil=未核（未查≠无流量）；false=已核零流量→epoch 数量近似
	// 成立；true=有流量→epoch 数量须重建。
	PostEpochFlow *bool
	// ReconNote ledger/native/rebase 对拍结论（spec bridge 逐行
	// 要素——O-33206 rebase 负腿=会计抹除非出金证据；空=未对拍）。
	ReconNote string
	// ShadowBaseProven 腿级 shadow base 覆盖证明（CTO 裁定——
	// asset 符号集只能粗筛不得作 InShadowBase 权威）。collector
	// 重建原消费径产逐腿证据（键=venue/account/asset/source_type/
	// leg_key 或等价逐腿声明）：非 nil 且 true=该腿被 shadow 向量
	// 消费实证覆盖；nil/false=无腿级证据 fail-closed
	// （InShadowBase=false，reason 分 coarse_hit_leg_unproven vs
	// 纯 residual absent）。禁按 asset 符号/比例分摊直觉赋值。
	ShadowBaseProven *bool
	// EarnRecon Earn epoch 数量重建证据（CN-014——lending-history
	// 逐小时行推断：纯本金=inventory−Σ全部post-epoch行earnings
	// 含首行，首行应计单列 EpochAccruedQty 走 SrcEarnAccrual 腿
	// 计一次——AssetQty 取 EpochPrincipalQty 本金腿与 accrued
	// 腿相加恰=inventory−post-first interest，禁本金混入应计
	// 双计）。nil=未重建（epoch 数量按腿 AssetQty 原值近似）；
	// 非 nil=collector 已按行证据重建，本字段为审计面非重算面。
	EarnRecon   *EarnEpochRecon
	EvidenceRef string
}

// CountedLeg 计费腿视图——InputLeg+计费标志（dedup/scope 判后）。
type CountedLeg struct {
	Leg     InputLeg
	Counted bool // false=net_group 去重落选 component（明细留痕不计费；落库列名 net_counted——CTO 裁定③：最终计入=Counted∧InScope，禁单凭 counted 误判）
	InScope bool // false=scope 非 active（列示不计入）
}

// StrikeAssembly Assemble 产出——State 决定 value 列可否落账。
type StrikeAssembly struct {
	State             StrikeState
	TotalAssetsUSD    *big.Rat // nil=rejected
	TotalLiabUSD      *big.Rat
	TotalNetAssetsUSD *big.Rat
	// OwnerTotalAssetsUSD owner_total_assets——当期全量计费腿净
	// 资产（含 residual/custody——COS#102063 分列①，current 语
	// 义非 base；"base"词位钉死归 epoch/restatement 基准本金，
	// CTO 术语红线——当期资本分层禁用 *_base 名）。
	OwnerTotalAssetsUSD *big.Rat
	// ManagedDeployableCapitalUSD managed_deployable_capital——
	// owner_total 剔除 residual_nondeployable/illiquid_or_dust 腿
	// 净贡献∧scope include_in_deployable=false 腿净贡献（COS#102063
	// 分列②+CTO 三重相交裁定——当期可部署资本真值，current 语义）。
	ManagedDeployableCapitalUSD *big.Rat
	NavPerUnit                  *big.Rat // nil=rejected
	UnitsOutstanding            *big.Rat
	MissingLegs                 []MissingLeg
	UnresolvedValUSD            *big.Rat // confidence=low ∨ notional_shadow 计费腿估值和
	UnresolvedItems             []string // 未决估值项描述（腿指纹）
	// UnresolvedAccruedIncomeUSD/COS#102094①——Earn 应计重建失败
	// 额显式列（request 透传——不属腿计费面属声明面）。
	UnresolvedAccruedIncomeUSD *big.Rat
	UnresolvedAccruedItems     []string
	PhantomWriteoffs           []PhantomWriteoff
	Counted                    []CountedLeg
	InputSnapshotHash          string
}

// AttributionDimType 归因维度类型（CTO 四轮③裁定——补
// strategy/risk-unit/net_group 维度；SATS 现货+swap 对冲组按
// net_group 聚合归因防两侧分计误判）。
type AttributionDimType string

const (
	AttrDimPortfolio AttributionDimType = "portfolio" // 总盘（dim_key=''）
	AttrDimStrategy  AttributionDimType = "strategy"  // 策略单元
	AttrDimRiskUnit  AttributionDimType = "risk_unit" // 风险单元
	AttrDimNetGroup  AttributionDimType = "net_group" // 对冲/净额组（SATS hedge 等）
)

// Attribution 每日归因八段——残差最后落。DimType/DimKey 为维度
// 键（CTO 四轮③）：同 nav_date 多维度行共存不互覆。
type Attribution struct {
	NavDate              time.Time
	DimType              AttributionDimType
	DimKey               string
	WealthPnL            *big.Rat
	PriceEffect          *big.Rat
	QuantityFlowEffect   *big.Rat
	RealizedIncome       *big.Rat
	Fees                 *big.Rat
	Funding              *big.Rat
	UnattributedResidual *big.Rat
	OwnerIntervention    *big.Rat
	// ScopeTransfer 资本形态迁移归因分量（O-100003 增补②——核销/
	// 回收类 bill：nondeployable 托管尘→deployable USDT 等 scope
	// 内迁移是存量重分类非 machine edge；单列剔除与
	// owner_intervention 同型，计入 known 分量解释 wealth_pnl
	// 但下游业绩/edge 口径排除）。
	ScopeTransfer *big.Rat
}
