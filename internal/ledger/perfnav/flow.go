package perfnav

import (
	"fmt"
	"math/big"
)

// flow.go —— 资金流份额化（spec②，Binance Portfolio Account 口径）：
//   pre_flow_nav_per_unit = pre_flow_total_net_assets / pre_flow_units
//   subscription: units_delta = amount_usd / pre_flow_nav_per_unit
//   redemption:   amount_usd  = redeemed_units × pre_flow_nav_per_unit
// owner 入金/出金不直接污染收益率——份额对价在流时点冻结，nav_per_unit
// 只由资产端估值变动驱动。owner_intervention_adjustment=owner 手动
// 交易盈亏——amount 直进净资产（units_delta=0 典型）改 nav_per_unit，
// 但归因面单列供 machine edge 剔除。

// PricedFlow 资金流定价结果——AmountUSD/UnitsDelta/NavPerUnitUsed
// 三件套回填持久化（flow 表列名对齐）。
type PricedFlow struct {
	AmountUSD         *big.Rat
	UnitsDelta        *big.Rat
	PreFlowNavPerUnit *big.Rat
	NavPerUnitUsed    *big.Rat
}

// PriceFlow 份额定价纯函数——preUnits/preNetAssets=流前 strike 态
// （上一 official/shadow strike 的 units_outstanding/total_net_assets）。
// subscription/redemption 校验方向与零值；owner_intervention_adjustment
// 透传（amount 即注入额，units_delta 照录——典型 0）。
func PriceFlow(preUnits, preNetAssets *big.Rat, f FlowRecord) (*PricedFlow, error) {
	if RatOrNil(preUnits).Sign() <= 0 {
		return nil, fmt.Errorf("perfnav: PriceFlow pre_units<=0")
	}
	preNPU, err := RatQuo(preNetAssets, preUnits)
	if err != nil {
		return nil, fmt.Errorf("perfnav: PriceFlow pre_nav_per_unit: %w", err)
	}
	out := &PricedFlow{PreFlowNavPerUnit: preNPU, NavPerUnitUsed: preNPU}

	switch f.FlowType {
	case FlowSubscription:
		if RatOrNil(f.AmountUSD).Sign() <= 0 {
			return nil, fmt.Errorf("perfnav: subscription amount<=0")
		}
		ud, err := RatQuo(f.AmountUSD, preNPU)
		if err != nil {
			return nil, err
		}
		out.AmountUSD = new(big.Rat).Set(f.AmountUSD)
		out.UnitsDelta = ud
	case FlowRedemption:
		if RatOrNil(f.UnitsDelta).Sign() >= 0 {
			return nil, fmt.Errorf("perfnav: redemption units_delta 须<0")
		}
		// redemption_amount = redeemed_units × pre_flow_nav_per_unit
		amt := new(big.Rat).Mul(new(big.Rat).Neg(f.UnitsDelta), preNPU)
		out.AmountUSD = amt
		out.UnitsDelta = new(big.Rat).Set(f.UnitsDelta)
	case FlowOwnerAdjust:
		out.AmountUSD = new(big.Rat).Set(f.AmountUSD)
		out.UnitsDelta = new(big.Rat).Set(f.UnitsDelta)
	default:
		return nil, fmt.Errorf("perfnav: 未知 flow_type %q", f.FlowType)
	}
	return out, nil
}

// ApplyFlowUnits 份额台账推进——strike 间资金流序贯应用：
// units(t) = units(t-1) + Σ units_delta（redemption 为负天然扣减）。
// 返回新份额总额——strike.UnitsOutstanding 的 caller 侧喂入。
func ApplyFlowUnits(prevUnits *big.Rat, flows []FlowRecord) (*big.Rat, error) {
	u := new(big.Rat).Set(prevUnits)
	for _, f := range flows {
		if f.UnitsDelta == nil {
			continue // owner_intervention_adjustment 常见 units_delta=0/NULL
		}
		u.Add(u, f.UnitsDelta)
	}
	return u, nil
}
