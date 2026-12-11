package perfnav

import (
	"math/big"
	"time"
)

// attribution.go —— 每日业绩归因八段（spec⑤）：
//   wealth_pnl=期净资产变动；已知分量（price_effect/quantity_flow/
//   realized_income/fees/funding/owner_intervention）由上游估计喂入；
//   unattributed_residual=wealth_pnl−已知分量合计——残差最后落，
//   禁已知分量反推残差（残差吸收未解释面=诚实口径）。
//   SATS 现货+swap 对冲组按 net_group 聚合归因（spec⑤——防两侧
//   分别误判 beta/edge）——聚合在上游腿面完成，本层只收已聚合值。

// AttributionInput 归因分量输入——nil 分量=0 贡献（残差吸收）。
type AttributionInput struct {
	WealthPnL          *big.Rat // 期净资产变动（strike.net(t)−strike.net(t-1)−Σ外部注资调整）
	PriceEffect        *big.Rat
	QuantityFlowEffect *big.Rat
	RealizedIncome     *big.Rat
	Fees               *big.Rat
	Funding            *big.Rat
	OwnerIntervention  *big.Rat // owner 手动交易盈亏——单列剔除 machine edge
	// ScopeTransfer 资本形态迁移分量（O-100003 增补②——核销/回收
	// 类 bill 的 scope 内迁移 USD 额：计 owner_total/managed_
	// deployable 存量口径，禁计 performance/edge——+63.12 尘埃
	// 回收实证：业主资本形态迁移非机器业绩，虚增=归因污染）。
	ScopeTransfer *big.Rat
}

// AssembleAttribution 残差最后落装配。dimType/dimKey=归因维度
// 键（CTO 四轮③裁定——strategy/risk_unit/net_group 维度补齐；
// SATS 现货+swap 对冲组由上游按 net_group 聚合喂入，本层按
// (nav_date,dim_type,dim_key) 独立成行防两侧分计误判）。
func AssembleAttribution(navDate time.Time, dimType AttributionDimType, dimKey string, in AttributionInput) *Attribution {
	known := new(big.Rat)
	for _, c := range []*big.Rat{
		in.PriceEffect, in.QuantityFlowEffect, in.RealizedIncome,
		in.Fees, in.Funding, in.OwnerIntervention, in.ScopeTransfer,
	} {
		known.Add(known, RatOrNil(c))
	}
	residual := new(big.Rat).Sub(RatOrNil(in.WealthPnL), known)
	return &Attribution{
		NavDate:              navDate,
		DimType:              dimType,
		DimKey:               dimKey,
		WealthPnL:            new(big.Rat).Set(RatOrNil(in.WealthPnL)),
		PriceEffect:          new(big.Rat).Set(RatOrNil(in.PriceEffect)),
		QuantityFlowEffect:   new(big.Rat).Set(RatOrNil(in.QuantityFlowEffect)),
		RealizedIncome:       new(big.Rat).Set(RatOrNil(in.RealizedIncome)),
		Fees:                 new(big.Rat).Set(RatOrNil(in.Fees)),
		Funding:              new(big.Rat).Set(RatOrNil(in.Funding)),
		UnattributedResidual: residual,
		OwnerIntervention:    new(big.Rat).Set(RatOrNil(in.OwnerIntervention)),
		ScopeTransfer:        new(big.Rat).Set(RatOrNil(in.ScopeTransfer)),
	}
}
