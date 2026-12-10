package perfnav

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// strike.go —— official NAV strike 装配（spec①③④⑤⑥ 验收面）：
//   scope filter（active 计入/余三态列示不计）→ net_group 去重
//   （aggregate 在则 component 不计费）→ asset/liability 分向量
//   → 完备性闸（缺 active 必需腿/缺价/份额非正=rejected_incomplete，
//   value 列不落）→ nav_per_unit=net_assets/units。
//   本函数纯计算零 IO——输入接线（venue/scope SSOT）在消费面另票。

// Assemble StrikeRequest→StrikeAssembly。rejected_incomplete 时
// TotalXxx/NavPerUnit 全 nil——半腿不静默成账（spec①）。
func Assemble(req StrikeRequest) (*StrikeAssembly, error) {
	a := &StrikeAssembly{
		UnitsOutstanding: req.UnitsOutstanding,
		Counted:          dedupAndScope(req.Legs),
	}

	// ── 完备性闸①：collector 声明的 active 缺腿 ──────────────
	for _, m := range req.Missing {
		if m.ScopeState == ScopeActive {
			a.MissingLegs = append(a.MissingLegs, m)
		}
	}
	// ── 完备性闸②：计费 active 腿缺价（qty≠0 无 price=无法估值）──
	for _, cl := range a.Counted {
		if !cl.Counted || !cl.InScope {
			continue
		}
		l := cl.Leg
		qtyNonZero := RatOrNil(l.AssetQty).Sign() != 0 || RatOrNil(l.LiabilityQty).Sign() != 0
		if qtyNonZero && l.PriceUSD == nil {
			a.MissingLegs = append(a.MissingLegs, MissingLeg{
				Venue: l.Venue, AccountID: l.AccountID, Asset: l.Asset,
				ScopeState: l.ScopeState, Reason: "price_absent",
			})
		}
	}
	// ── 完备性闸③：份额非正=无法份额化 ──────────────────────
	if RatOrNil(req.UnitsOutstanding).Sign() <= 0 {
		a.MissingLegs = append(a.MissingLegs, MissingLeg{
			ScopeState: ScopeActive, Reason: "units_nonpositive",
		})
	}
	// ── 完备性闸④：official 枚举依据闸（COS 补证②硬口径）——
	// ledger 盲区链双向失真实证（漏消费+幻影残差），official 只
	// 认 venue/account/asset 直读全量枚举；intraday shadow 探索面
	// 豁免（shadow 本就不得转正）。
	if !req.Intraday && req.EnumerationBasis != EnumVenueDirect {
		a.MissingLegs = append(a.MissingLegs, MissingLeg{
			ScopeState: ScopeActive,
			Reason:     "enumeration_basis_not_venue_direct:" + string(req.EnumerationBasis),
		})
	}

	rejected := len(a.MissingLegs) > 0

	// ── 计费：counted∩active 腿 asset/liability 分向量求和 ──
	assets := new(big.Rat)
	liabs := new(big.Rat)
	unresolved := new(big.Rat)
	nonDeployable := new(big.Rat) // residual/尘腿净贡献——deployable 剔除面
	for _, cl := range a.Counted {
		if !cl.Counted || !cl.InScope {
			continue
		}
		l := cl.Leg
		av := RatMul(l.AssetQty, l.PriceUSD)
		lv := RatMul(l.LiabilityQty, l.PriceUSD)
		assets.Add(assets, av)
		liabs.Add(liabs, lv)
		// unresolved_valuation 不得静默零（COS 补证）：isUnresolvedLeg
		// 单源判据——confidence=low ∨ 空置信（未声明确定性=不得静默
		// 当高）∨ notional_shadow 估值模型——residual/custody 资产的
		// 显式缺口面（bridge.go 同判据引用防双源漂移）。
		if isUnresolvedLeg(l) {
			unresolved.Add(unresolved, new(big.Rat).Add(av, lv))
			a.UnresolvedItems = append(a.UnresolvedItems, legKey(l))
		}
		// COS#102063 资本口径分列：residual_nondeployable/
		// illiquid_or_dust 腿净贡献记非部署面——计 owner_total
		// 不进 managed_deployable。
		if l.CapitalClass == CapResidualNondeploy || l.CapitalClass == CapIlliquidDust {
			nonDeployable.Add(nonDeployable, new(big.Rat).Sub(av, lv))
		}
	}
	a.UnresolvedValUSD = unresolved

	if rejected {
		a.State = StrikeRejectedIncomplete
		return a, nil
	}

	net := new(big.Rat).Sub(assets, liabs)
	npu, err := RatQuo(net, req.UnitsOutstanding)
	if err != nil {
		return nil, fmt.Errorf("perfnav: nav_per_unit: %w", err)
	}
	a.TotalAssetsUSD = assets
	a.TotalLiabUSD = liabs
	a.TotalNetAssetsUSD = net
	// 资本口径分列（COS#102063）：owner_total=全量计费腿净资产
	// （=net 显式列不兼任）；managed_deployable=net−非部署腿净贡献。
	a.OwnerTotalCapitalUSD = new(big.Rat).Set(net)
	a.ManagedDeployableUSD = new(big.Rat).Sub(net, nonDeployable)
	a.NavPerUnit = npu
	if req.Intraday {
		a.State = StrikeShadow
	} else {
		a.State = StrikeOfficial
	}
	a.InputSnapshotHash = snapshotHash(req.Legs)
	return a, nil
}

// dedupAndScope 两阶段判计——①net_group 内 aggregate 在则 component
// 落选（Counted=false 明细留痕）；②scope_state≠active → InScope=false
// 列示不计入。返回与入参等长的 CountedLeg（序保持）。
func dedupAndScope(legs []InputLeg) []CountedLeg {
	out := make([]CountedLeg, len(legs))
	// ① net_group 聚合检测
	hasAgg := map[string]bool{}
	for _, l := range legs {
		if l.NetGroup != "" && l.NetRole == NetAggregate {
			hasAgg[l.NetGroup] = true
		}
	}
	for i, l := range legs {
		cl := CountedLeg{Leg: l, Counted: true, InScope: l.ScopeState == ScopeActive}
		if l.NetGroup != "" && l.NetRole == NetComponent && hasAgg[l.NetGroup] {
			cl.Counted = false
		}
		out[i] = cl
	}
	return out
}

// DeploymentRatio deployment_ratio 报表口径（spec④ 三分层指标）——
// deployed_capital/total_net_assets。deployed=nil→nil（显式缺不估，
// 与 risk_adjusted_equity 同律）；net≤0→err（分母非正比值无义，
// 拒算不静默——rejected strike 无 net 可比）。
func DeploymentRatio(deployedCapitalUSD, netAssetsUSD *big.Rat) (*big.Rat, error) {
	if deployedCapitalUSD == nil {
		return nil, nil
	}
	net := RatOrNil(netAssetsUSD)
	if net.Sign() <= 0 {
		return nil, fmt.Errorf("perfnav: deployment_ratio 分母 net<=0")
	}
	return new(big.Rat).Quo(new(big.Rat).Set(deployedCapitalUSD), net), nil
}

// isUnresolvedLeg 未决估值判据单源——unresolved_valuation_value
// 汇总与 residual bridge InUnresolved 双消费面共用（判据漂移=
// 两面对同一腿结论打架）。
func isUnresolvedLeg(l InputLeg) bool {
	return l.Confidence == ConfLow || l.Confidence == "" ||
		l.ValuationModel == ValNotionalShadow
}

// legKey 腿指纹（unresolved_items/missing 描述用——venue/account/
// asset/source_type 四元组可溯）。
func legKey(l InputLeg) string {
	return fmt.Sprintf("%s/%s/%s/%s", l.Venue, l.AccountID, l.Asset, l.SourceType)
}

// snapshotHash 输入快照哈希——规范序列化腿全集 sha256（重放/审计
// 锚：同输入集合同 hash；含非计费腿——快照=事实面非计费面）。
func snapshotHash(legs []InputLeg) string {
	sorted := make([]InputLeg, len(legs))
	copy(sorted, legs)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := legKey(sorted[i]), legKey(sorted[j])
		if a != b {
			return a < b
		}
		return RatDecimal(sorted[i].AssetQty, 8) < RatDecimal(sorted[j].AssetQty, 8)
	})
	var sb strings.Builder
	for _, l := range sorted {
		pre := "u" // 未声明=unknown
		if l.PreEpochExists != nil {
			if *l.PreEpochExists {
				pre = "t"
			} else {
				pre = "f"
			}
		}
		fmt.Fprintf(&sb, "%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%d|%s\n",
			l.Venue, l.AccountID, l.Asset,
			RatDecimal(l.AssetQty, 18), RatDecimal(l.LiabilityQty, 18),
			RatOrNil(l.PriceUSD).RatString(),
			l.SourceType, l.ScopeState, l.NetGroup, l.NetRole,
			l.CapitalClass, l.SourceTS.Unix(), pre)
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}
