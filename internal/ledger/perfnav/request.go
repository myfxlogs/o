package perfnav

import (
	"math/big"
	"time"
)

// request.go —— NAV 装配请求面声明（O-99995）：PhantomWriteoff
// 账本残差修账声明/MissingLeg collector 读败声明/FlowRecord
// 资金流/StrikeRequest 一次 strike 输入——与 types.go 值域枚举
// 分件过行闸。

// PhantomWriteoff 账本残差修账声明（COS#102123 定案——BTT/SHIB 型：
// ledger funding 残差 +320000/+82258.63 精确等于 2025 withdrawal
// raw fee 同额——不是资产，是提币费未簿费用缺腿）。修账方向=费用
// 补簿+归零+bill 证据链留痕；不得列 unresolved asset、不得虚增
// capital base、不得把费用当资产核销。Assemble 校验 FeeQty 与
// LedgerClaim 同额+FeeBillRef 在案——缺费证=声明不成立→
// rejected_incomplete（禁「看着像幻影」就核销）。
type PhantomWriteoff struct {
	Venue       string
	AccountID   string
	Asset       string
	LedgerClaim *big.Rat // 账本残差量（=FeeQty 同额实证）
	FeeQty      *big.Rat // 2025 withdrawal raw fee 同额——必填非 nil
	FeeBillRef  string   // 提现费 bill 证据链锚——必填非空
	Reason      string   // 修账判词（fee_repair+归零依据）
	EvidenceRef string
}

// BaselineKind 基准本金类别——epoch=纪元确立基准，restatement=
// 重述基准（restates_baseline_id 指回被重述行）。
type BaselineKind string

const (
	BaselineEpoch       BaselineKind = "epoch"
	BaselineRestatement BaselineKind = "restatement"
)

// BaselineStatus 基准状态——shadow=待正式确认，official=正式基准。
// append-only：shadow→official 禁 UPDATE 翻态，须插新 official 行。
type BaselineStatus string

const (
	BaselineShadow   BaselineStatus = "shadow"
	BaselineOfficial BaselineStatus = "official"
)

// BaselineRecord epoch/restatement 基准本金行（CTO 裁定——baseline
// 与 post-epoch flow 分模型：capital_base=基准本金语义合法，
// 区别于当期 owner_total_assets current 语义；12354.2889@1.0 是
// shadow baseline 不是资金流，不进 fin_perf_nav_flow）。
type BaselineRecord struct {
	BaselineID         string
	NavDate            time.Time
	Kind               BaselineKind
	Status             BaselineStatus
	CapitalBaseUSD     *big.Rat
	UnitsOutstanding   *big.Rat
	NavPerUnit         *big.Rat
	RestatesBaselineID string // restatement 必填指回被重述 baseline_id
	EvidenceRef        string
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
	DedupeKey   string   // 必填非空稳定唯一（CTO 裁定——空键 WriteFlow fail-closed；UNIQUE(NULL) 不冲突防重放双发，owner_adjust 同不得留后门）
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
	EnumerationBasis EnumerationBasis
	// BaselineID/BaselineStatus 本 strike 引用的基准本金版本键
	// （CTO 裁定——strike 显式引用 baseline_id；official strike
	// 不得引用 shadow baseline→完备性闸⑥ rejected_incomplete；
	// shadow/intraday 可引 shadow baseline 如 epoch 种子）。
	BaselineID     string
	BaselineStatus BaselineStatus
	Legs           []InputLeg
	Missing        []MissingLeg
	// UnresolvedAccruedIncomeUSD/COS#102094①：earnings=lifetime
	// 累计收益字段非未兑付余额——epoch 未实现 Earn 应计入
	// owner_total 须由 earn_interest 高水位+realization/reset 证据
	// +venue bill 链重建 earnings_cum−realized_cum；重建失败部分
	// 显式列此（不置零不盲加）。重建成功部分以 SrcEarnAccrual 腿
	// 入场（qty=未实现额，evidence_ref=bill 链）。
	UnresolvedAccruedIncomeUSD *big.Rat
	UnresolvedAccruedItems     []string
	// PhantomWriteoffs 账本幻影核销声明（COS 补证③ BTT/SHIB 型）——
	// venue 直读无此资产的账本残差显式核销留痕，不构成资本。
	PhantomWriteoffs []PhantomWriteoff
	// RestrikeEvidence official→official 重述证据锚（CTO 裁定②——
	// 同日 official 存在后重述须显式 restrike evidence；空=禁覆写。
	// shadow/rejected_incomplete→任意态不受此限；official→
	// shadow/rejected_incomplete 恒禁——schema 触发器+writepath
	// 双层 fail-closed）。
	RestrikeEvidence   string
	UnitsOutstanding   *big.Rat // 必需>0——0/负=无法份额化→rejected
	Intraday           bool     // true=shadow 面（不得写 official）
	ValuationConf      string   // high/medium/low——epoch 种子=shadow_pending
	RiskAdjEquityUSD   *big.Rat // 可空=显式缺（venue adjEq 只属风险口径）
	DeployedCapitalUSD *big.Rat // 可空=显式缺
}
