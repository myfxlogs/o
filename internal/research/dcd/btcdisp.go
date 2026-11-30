// btcdisp.go —— 挖矿 BTC 多策略比价面评分件（O-49274，判词钦定不议）：
// 策略枚举{裸持/DCD备兑call梯(滚动卖call收溢价,虚值10-30%档)/
// OKX空腿对冲/BTC活期理财}，每策略产期望收益评分+敞口标注。
// 评分口径（spec 钦定）：息率或溢价率×被行权概率−资金/费用成本。
//
// 机械模型（全部显式可溯，禁黑箱）：
//
//	DCD梯腿=卖出虚值call收APR收益，代价=上行让渡——期望净值=
//	息率×期限 − 看涨期权价值（BS r=0 前向=spot，σ=config）；
//	「被卖走概率」=N(d2) 数字期权近似（行权档注记非精确希腊字母）。
//	OKX对冲腿=永续空头吃正资金费（funding>0 时空头收），成本=
//	往返手续费 APR 化+负费率反向付息。
//	BTC理财=md_earn_rate BTC 现价×期限；率缺席=unevaluable 不臆造。
//	裸持=基准零分（对照锚——评分面只排序不裁定）。
//
// 裁定前零处置：本件纯函数+只读拍——不产交易腿/提案/仓位行。
package dcd

import (
	"math"
	"sort"
)

// DispLeg DCD call 候选腿（md_dcd_product 投影——只取评分所需三字段）。
type DispLeg struct {
	ProductID string
	Strike    float64 // 行权价
	APR       float64 // 年化息率小数
	TermDays  float64 // 期限天数
}

// DispInput 比价面输入（全显式注入——测试夹具直喂，生产=cmd 装配读
// md_ticks/md_dcd_product/md_earn_rate/md_funding）。
type DispInput struct {
	Spot        float64   // BTC-USDT 现价
	BTCAmount   float64   // 挖矿 BTC 总量（USD 评分分母=Spot×Amount）
	HorizonDays float64   // 评分窗（默认 30d——滚动策略年化口径归一）
	Sigma       float64   // 年化波动率（默认 0.6——BTC 量级钉档）
	FeeBps      float64   // 对冲腿往返成本 bps（默认 10——taker×2 量级）
	Funding8h   *float64  // 最新资金费率/期（nil=缺席→对冲腿 unevaluable）
	EarnBTC     *float64  // BTC 活期理财年化小数（nil=率缺席）
	Legs        []DispLeg // DCD call 候选（生产=md_dcd_product C 向）
}

// DispRow 单策略评分行（产出面=ops_event 量表 JSON——排序+敞口同帧）。
type DispRow struct {
	Strategy   string             `json:"strategy"`
	ScoreAPR   *float64           `json:"score_apr"`  // 年化期望收益小数（nil=不可评估）
	ScoreUSD   *float64           `json:"score_usd"`  // 评分窗期望收益 USD
	Exposure   string             `json:"exposure"`   // 敞口标注
	PExercise  *float64           `json:"p_exercise"` // 被卖走概率档（DCD 腿）
	Components map[string]float64 `json:"components"` // 分解显式（yield/cost/funding/fee）
	Note       string             `json:"note,omitempty"`
}

// normCDF 标准正态 CDF（math.Erf 实现——零依赖）。
func normCDF(x float64) float64 { return 0.5 * (1 + math.Erf(x/math.Sqrt2)) }

// bsCallUndisc BS 看涨价值（r=0 前向=spot——卖出腿期望让渡成本；
// σ/T 缺位返 0=内在值近似不臆造时间价值）。
func bsCallUndisc(spot, strike, sigma, tYears float64) (call, pEx float64) {
	if spot <= 0 || strike <= 0 || sigma <= 0 || tYears <= 0 {
		return math.Max(0, spot-strike), 0
	}
	sq := sigma * math.Sqrt(tYears)
	d1 := (math.Log(spot/strike) + 0.5*sigma*sigma*tYears) / sq
	d2 := d1 - sq
	return spot*normCDF(d1) - strike*normCDF(d2), normCDF(d2)
}

// impliedSigmaOf 报价面隐含σ反解（业主令11-30——DCD APR=venue给腿
// 的期权溢价年化，反解BSσ=市场对该档行权价的波动率定价——市场
// 真金投票的风险中性共识，非我方动量假设）。premFrac=溢价占名义
// 比（≈APR×tYears）；bisection σ∈[0.02,3]，prem≤内在值→返下限档
// （贴价报价即内在值，无时间价值可解）。
func impliedSigmaOf(spot, strike, tYears, premFrac float64) float64 {
	if spot <= 0 || strike <= 0 || tYears <= 0 {
		return 0
	}
	premUSD := premFrac * spot
	intrinsic := math.Max(0, spot-strike)
	if premUSD <= intrinsic {
		return 0.02
	}
	lo, hi := 0.02, 3.0
	for i := 0; i < 60; i++ {
		mid := (lo + hi) / 2
		call, _ := bsCallUndisc(spot, strike, mid, tYears)
		if call < premUSD {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// ScoreDisp 四策略期望收益评分（纯函数——排序 desc ScoreAPR，nil 沉底；
// 裸持=0 基准锚非「最优」断言）。
func ScoreDisp(in DispInput) []DispRow {
	h := in.HorizonDays
	if h <= 0 {
		h = 30
	}
	sigma := in.Sigma
	if sigma <= 0 {
		sigma = 0.6
	}
	notional := in.Spot * in.BTCAmount
	rows := make([]DispRow, 0, 4)

	// ① 裸持——基准锚：期望收益=0（方向敞口全留），不评分只对照。
	zero := 0.0
	rows = append(rows, DispRow{Strategy: "bare_hold", ScoreAPR: &zero,
		ScoreUSD: &zero, Exposure: "delta_long_unhedged",
		Components: map[string]float64{}, Note: "基准锚——不持币收益不评分"})

	// ② DCD 备兑 call 梯——虚值 10-30% 档等权滚动：腿分=息率−让渡
	// 成本（BS 期权价值/Spot/T 年化化）；无合格腿=0+显形 note。
	var legs []DispLeg
	for _, l := range in.Legs {
		if in.Spot > 0 && l.Strike >= in.Spot*1.10 && l.Strike <= in.Spot*1.30 &&
			l.APR > 0 && l.TermDays > 0 {
			legs = append(legs, l)
		}
	}
	sort.SliceStable(legs, func(i, j int) bool { return legs[i].APR > legs[j].APR })
	if len(legs) > 3 {
		legs = legs[:3] // 梯上限 3 腿——等权分散非集中押注
	}
	if len(legs) == 0 {
		rows = append(rows, DispRow{Strategy: "dcd_ladder", Exposure: "delta_long_upside_capped",
			Components: map[string]float64{}, Note: "no_qualifying_legs——虚值10-30%档零在册"})
	} else {
		// 报价面隐含σ（业主令11-30）：每腿APR×t=venue溢价反解σ_i,
		// 中位σ_mkt=市场共识波动率水平——用它定价每腿让渡成本,
		// APR高于σ_mkt隐含公允值的腿=真富溢价正分;腿集空/退化
		// 回退 in.Sigma(0.6) 假设档。
		var sigs []float64
		for _, l := range legs {
			t := l.TermDays / 365
			if s := impliedSigmaOf(in.Spot, l.Strike, t, l.APR*t); s > 0 {
				sigs = append(sigs, s)
			}
		}
		sigmaMkt := sigma
		if n := len(sigs); n > 0 {
			sort.Float64s(sigs)
			if n%2 == 1 {
				sigmaMkt = sigs[n/2]
			} else {
				sigmaMkt = (sigs[n/2-1] + sigs[n/2]) / 2
			}
		}
		var sumAPR, sumP, wsum float64
		for _, l := range legs {
			t := l.TermDays / 365
			call, pEx := bsCallUndisc(in.Spot, l.Strike, sigmaMkt, t)
			// 腿年化净分=息率 − 让渡成本年化（call/Spot/T→APR 空间）。
			legAPR := l.APR - call/(in.Spot*t)
			sumAPR += legAPR
			sumP += pEx
			wsum++
		}
		apr := sumAPR / wsum
		pEx := sumP / wsum
		usd := apr * notional * h / 365
		rows = append(rows, DispRow{Strategy: "dcd_ladder", ScoreAPR: &apr, ScoreUSD: &usd,
			Exposure: "delta_long_upside_capped_10_30pct", PExercise: &pEx,
			Components: map[string]float64{"legs": wsum, "mean_apr": sumAPR / wsum,
				"sigma_mkt": sigmaMkt},
			Note: "滚动卖call收息——上行让渡按报价面隐含σ定价"})
	}

	// ③ OKX 空腿对冲——永续空头 delta 中性吃 funding：carry=费率×
	// 期/年（1095 期/年 8h 制）−往返费 APR 化；费率缺席=unevaluable。
	if in.Funding8h == nil {
		rows = append(rows, DispRow{Strategy: "okx_hedge", Exposure: "delta_neutral",
			Components: map[string]float64{}, Note: "funding_rate_absent——判据缺位不臆造"})
	} else {
		f := *in.Funding8h
		feeAPR := (in.FeeBps / 10000) * (365 / h) * 2 // 开+平往返
		apr := f*1095 - feeAPR                        // funding>0 空头收；<0 反向付息自然显负
		usd := apr * notional * h / 365
		rows = append(rows, DispRow{Strategy: "okx_hedge", ScoreAPR: &apr, ScoreUSD: &usd,
			Exposure: "delta_neutral_perp_short", PExercise: nil,
			Components: map[string]float64{"funding_8h": f, "fee_apr": feeAPR},
			Note:       "永续空腿对冲——资金费率 carry，保证金/基差风险另注"})
	}

	// ④ BTC 活期理财——md_earn_rate BTC 现率；率缺席=unevaluable。
	if in.EarnBTC == nil {
		rows = append(rows, DispRow{Strategy: "btc_savings", Exposure: "delta_long_locked",
			Components: map[string]float64{}, Note: "btc_earn_rate_absent——OKX earn BTC 率未采"})
	} else {
		apr := *in.EarnBTC
		usd := apr * notional * h / 365
		rows = append(rows, DispRow{Strategy: "btc_savings", ScoreAPR: &apr, ScoreUSD: &usd,
			Exposure:   "delta_long_locked_earn",
			Components: map[string]float64{"earn_apr": apr},
			Note:       "活期理财——流动性锁定换息"})
	}

	sort.SliceStable(rows, func(i, j int) bool {
		ai, aj := rows[i].ScoreAPR, rows[j].ScoreAPR
		if ai == nil && aj == nil {
			return rows[i].Strategy < rows[j].Strategy
		}
		if ai == nil {
			return false // nil 沉底
		}
		if aj == nil {
			return true
		}
		return *ai > *aj
	})
	return rows
}
