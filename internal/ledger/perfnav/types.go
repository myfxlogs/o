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
	EnumUnspecified EnumerationBasis = ""             // 未声明——official 视同不完备
)

// CapitalClass 资本归属分类（COS 裁定 ops_event#102063——official
// capital truth 禁一数兼任冲突口径）：residual 正资产计
// owner_total_capital_base 但标 residual_nondeployable/
// illiquid_or_dust 不进 managed_deployable_capital_base；估值不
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
	// CapitalClass 资本归属分类（COS#102063）——deployable 缺省；
	// residual_nondeployable/illiquid_or_dust 腿计 owner_total
	// 不进 managed_deployable（residual/custody 显式桥接面）。
	CapitalClass CapitalClass
	EvidenceRef  string
}

// MissingLeg collector 声明的读败/缺席腿——scope_state=active 的
// 缺席=official 不可写（rejected_incomplete）。
type MissingLeg struct {
	Venue      string     `json:"venue"`
	AccountID  string     `json:"account_id"`
	Asset      string     `json:"asset"`
	ScopeState ScopeState `json:"scope_state"`
	Reason     string     `json:"reason"`
}

// FlowRecord 资金流——subscription=amount/pre_flow_nav_per_unit 发
// 份额；redemption=redeemed_units×pre_flow_nav_per_unit 兑付；
// owner_intervention_adjustment=owner 手动盈亏注入（units_delta=0
// 典型——amount 直进净资产改 nav_per_unit，供归因剔除）。
type FlowRecord struct {
	FlowTS      time.Time
	NavDate     time.Time // 生效 strike 日
	FlowType    FlowType
	AmountUSD   *big.Rat
	UnitsDelta  *big.Rat // redemption 为负
	DedupeKey   string   // 空=不幂等键（DB NULL 不撞唯一）
	EvidenceRef string
}

// StrikeRequest 一次 strike 装配输入——Legs 全量（含非 active 列示
// 腿），Missing collector 读败声明，UnitsOutstanding=本 nav_date
// 资金流结算后份额（caller 经 ApplyFlow 序贯应用）。
type StrikeRequest struct {
	NavDate      time.Time
	StrikeTS     time.Time // UTC 00:00 钉死
	ScopeVersion string
	// EnumerationBasis 输入枚举依据——official（非 intraday）必须
	// EnumVenueDirect，否则 rejected_incomplete（COS 补证②硬口径：
	// 盲区链双向失真实证，ledger 派生不作枚举基）。
	EnumerationBasis   EnumerationBasis
	Legs               []InputLeg
	Missing            []MissingLeg
	UnitsOutstanding   *big.Rat // 必需>0——0/负=无法份额化→rejected
	Intraday           bool     // true=shadow 面（不得写 official）
	ValuationConf      string   // high/medium/low——epoch 种子=shadow_pending
	RiskAdjEquityUSD   *big.Rat // 可空=显式缺（venue adjEq 只属风险口径）
	DeployedCapitalUSD *big.Rat // 可空=显式缺
}

// CountedLeg 计费腿视图——InputLeg+计费标志（dedup/scope 判后）。
type CountedLeg struct {
	Leg     InputLeg
	Counted bool // false=net_group 去重落选 component（明细留痕不计费）
	InScope bool // false=scope 非 active（列示不计入）
}

// StrikeAssembly Assemble 产出——State 决定 value 列可否落账。
type StrikeAssembly struct {
	State             StrikeState
	TotalAssetsUSD    *big.Rat // nil=rejected
	TotalLiabUSD      *big.Rat
	TotalNetAssetsUSD *big.Rat
	// OwnerTotalCapitalUSD owner_total_capital_base——全量计费腿
	// 净资产（含 residual/custody——COS#102063 分列①，与 performance
	// NAV 净资产同值但口径独立显式列，不兼任）。
	OwnerTotalCapitalUSD *big.Rat
	// ManagedDeployableUSD managed_deployable_capital_base——
	// owner_total 剔除 residual_nondeployable/illiquid_or_dust 腿
	// 净贡献（COS#102063 分列②——可部署资本真值）。
	ManagedDeployableUSD *big.Rat
	NavPerUnit           *big.Rat // nil=rejected
	UnitsOutstanding     *big.Rat
	MissingLegs          []MissingLeg
	UnresolvedValUSD     *big.Rat // confidence=low ∨ notional_shadow 计费腿估值和
	UnresolvedItems      []string // 未决估值项描述（腿指纹）
	Counted              []CountedLeg
	InputSnapshotHash    string
}

// Attribution 每日归因八段——残差最后落。
type Attribution struct {
	NavDate              time.Time
	WealthPnL            *big.Rat
	PriceEffect          *big.Rat
	QuantityFlowEffect   *big.Rat
	RealizedIncome       *big.Rat
	Fees                 *big.Rat
	Funding              *big.Rat
	UnattributedResidual *big.Rat
	OwnerIntervention    *big.Rat
}
