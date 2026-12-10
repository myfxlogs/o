package perfnav

import (
	"math/big"
	"time"
)

// bridge.go —— epoch 重算 residual asset bridge（COS 补证④）：
// 全量输入腿逐条出桥——数量/价格/epoch 前已存在/是否纳入 shadow
// base/计费去向/未纳入原因。shadow base v1 向量=caller 供资产符号
// 集合（USDT/USD/BTC/SATS——O-99995 初始口径）；residual/custody
// 腿（NFT/AVAX/DOGE/ETH/FIL/COMP/MEW、Earn 应计等约 25.23 USD 级
// 缺口）显式列示，禁快照静默消失。bridge=纯计算零 IO——epoch 重算
// 消费面（等 O-99980 scope SSOT）落账/渲染本输出。

// BridgeEntry 单腿桥接行——ValueUSD=asset_value−liability_value
// （腿对净资产贡献，可负）。
type BridgeEntry struct {
	Venue          string
	AccountID      string
	Asset          string
	AssetQty       *big.Rat
	LiabilityQty   *big.Rat
	PriceUSD       *big.Rat // nil=未定价
	ValueUSD       *big.Rat // 净贡献=asset_val−liab_val
	SourceType     SourceType
	ScopeState     ScopeState
	ValuationModel ValuationModel // 估值源（COS 补证③桥接五要素+1）
	Confidence     Confidence
	CapitalClass   CapitalClass // ownership 分类（deployable/residual_nondeployable/illiquid_or_dust）
	PreEpochExists *bool        // nil=未知（未声明且无 epoch 前观测实证）
	LegKey         string       // 稳定可重放腿身份（唯一键成员——DCD 多腿区分锚）
	PriceSource    string       // 估值价格源标识（spec 逐行要素）
	PostEpochFlow  *bool        // nil=未核 false=零流量 true=有流量（epoch 数量近似判据）
	ReconNote      string       // ledger/native/rebase 对拍结论（spec 逐行要素）
	// InShadowBase 腿级覆盖裁定（CTO 裁定——asset 符号集只能粗筛
	// 不得作权威）：=InputLeg.ShadowBaseProven 显式逐腿证据；无腿级
	// 证据 fail-closed=false。同 asset 可部分腿 covered/部分
	// uncovered——符号粗集同命中不改变逐腿判定。
	InShadowBase bool
	// EarnRecon Earn epoch 数量重建证据透传（CN-014——nil=非
	// Earn 腿/未重建；审计面非重算面）。
	EarnRecon    *EarnEpochRecon
	CountedInNav bool   // counted∩active——计入资产向量
	Deployable   bool   // counted∩active∩capital_class=deployable——managed_deployable 成员（COS#102063）
	InUnresolved bool   // 计入 unresolved_valuation_value
	Reason       string // 未纳入 shadow base/未计费原因——空=基内正常计
}

// ResidualBridge 装配面全腿→桥接向量（含非计费腿——桥接=事实面
// 非计费面）。epochTS=业绩 epoch（2026-12-10 00:00Z）；shadowBaseAssets
// =shadow base v1 资产符号粗筛集（caller 供——本包不内嵌口径防漂移；
// 仅用于 reason 分类，InShadowBase 权威=腿级 ShadowBaseProven 证据，
// CTO 裁定：符号集不得作覆盖权威）。
//
// PreEpochExists 判定序（禁猜律）：
//  1. 腿显式声明（InputLeg.PreEpochExists 非 nil）——collector 流量
//     史/首见证据判定，权威；
//  2. SourceTS 早于 epoch——事实时点观测早于 epoch=epoch 前已存在
//     实证（观测即存在推断成立）；
//  3. 余=未知 nil——读时点晚于 epoch 不得反推「不存在」（余额读数
//     时点≠资产诞生时点；epoch 后零流量才是 collector 判据原料）。
func ResidualBridge(a *StrikeAssembly, epochTS time.Time, shadowBaseAssets map[string]bool) []BridgeEntry {
	out := make([]BridgeEntry, 0, len(a.Counted))
	for _, cl := range a.Counted {
		l := cl.Leg
		av := RatMul(l.AssetQty, l.PriceUSD)
		lv := RatMul(l.LiabilityQty, l.PriceUSD)
		value := new(big.Rat).Sub(av, lv)
		inNav := cl.Counted && cl.InScope
		inCoarse := shadowBaseAssets[l.Asset]
		inBase := l.ShadowBaseProven != nil && *l.ShadowBaseProven
		out = append(out, BridgeEntry{
			Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
			AssetQty:       new(big.Rat).Set(RatOrNil(l.AssetQty)),
			LiabilityQty:   new(big.Rat).Set(RatOrNil(l.LiabilityQty)),
			PriceUSD:       cloneRat(l.PriceUSD),
			ValueUSD:       value,
			SourceType:     l.SourceType,
			ScopeState:     l.ScopeState,
			ValuationModel: l.ValuationModel,
			Confidence:     l.Confidence,
			CapitalClass:   l.CapitalClass,
			PreEpochExists: preEpochOf(l, epochTS),
			LegKey:         l.LegKey,
			PriceSource:    l.PriceSource,
			PostEpochFlow:  l.PostEpochFlow,
			ReconNote:      l.ReconNote,
			InShadowBase:   inBase,
			EarnRecon:      l.EarnRecon,
			CountedInNav:   inNav,
			Deployable: inNav && l.ScopeDeployable &&
				(l.CapitalClass == "" || l.CapitalClass == CapDeployable),
			InUnresolved: inNav && isUnresolvedLeg(l),
			Reason:       bridgeReason(cl, inBase, inCoarse),
		})
	}
	// 账本残差修账声明面入桥（COS#102123 BTT/SHIB 型）——残差
	// 精确等于 withdrawal raw fee 同额=未簿费用缺腿：非资产
	// 不计价，CountedInNav/Deployable 恒 false，Reason=
	// fee_repair_writeoff 锚（费用补簿+归零+bill 证据链）。
	for _, p := range a.PhantomWriteoffs {
		out = append(out, BridgeEntry{
			Venue: p.Venue, AccountID: p.AccountID, Asset: p.Asset,
			AssetQty:     new(big.Rat).Set(RatOrNil(p.LedgerClaim)),
			ValueUSD:     new(big.Rat),
			ScopeState:   ScopeExcluded, // 修账面=非资产——列示不计入
			CapitalClass: CapDeployable,
			CountedInNav: false, Deployable: false, InUnresolved: false,
			Reason: "fee_repair_writeoff:" + p.Reason,
		})
	}
	return out
}

// preEpochOf epoch 前已存在判定——判定序见 ResidualBridge 注。
func preEpochOf(l InputLeg, epochTS time.Time) *bool {
	if l.PreEpochExists != nil {
		return l.PreEpochExists
	}
	if !l.SourceTS.IsZero() && l.SourceTS.Before(epochTS) {
		b := true
		return &b
	}
	return nil
}

// bridgeReason 未纳入 shadow base/未计费原因——判定序与计费面同构
// （scope→dedup→覆盖证据）。inCoarse=asset 符号粗筛命中（仅分类
// 用——CTO 裁定：无腿级证据 fail-closed，reason 显式分
// asset_symbol_coarse_hit_leg_unproven vs 纯 residual absent；
// earn_accrual 腿在粗集外保留专属口径注记）。
func bridgeReason(cl CountedLeg, inBase, inCoarse bool) string {
	l := cl.Leg
	switch {
	case !cl.InScope:
		return "scope_" + string(l.ScopeState) + "_not_counted"
	case !cl.Counted:
		return "net_group_dedup_component"
	case !inBase:
		if inCoarse {
			return "asset_symbol_coarse_hit_leg_unproven"
		}
		if l.SourceType == SrcEarnAccrual {
			return "earn_accrual_not_in_shadow_base"
		}
		return "residual_not_in_shadow_base_v1"
	}
	return ""
}

// cloneRat *big.Rat 深拷（nil→nil）——桥接行与装配面解耦防别名改。
func cloneRat(r *big.Rat) *big.Rat {
	if r == nil {
		return nil
	}
	return new(big.Rat).Set(r)
}
