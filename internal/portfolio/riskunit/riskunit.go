// Package riskunit —— 风险单位 canonical 纯函数层（工单O-54602 B1）。
// 公式锚=Ralph Vince《Mathematics of Money Management》(1992) 原书编号——
// 源文本归档 /opt/o-research/artifacts/MathematicsMoneyManagement_1992_en.txt。
// 纯函数零 IO：f 值/族参数全由调用方（配置键域）喂入，本包不定任何 f——
// 度量层只换算，行为判据归上游（策略评估与仓位 canon）。
package riskunit

import "math"

// HPR 单笔持有期收益（原书§1：HPR=1+f×(−Trade/BiggestLoss)，BiggestLoss<0 传原值）。
func HPR(trade, biggestLoss, f float64) float64 {
	if biggestLoss >= 0 || f <= 0 {
		return 0
	}
	return 1 + f*(-trade/biggestLoss)
}

// TWR 期末相对财富（原书§1：TWR=∏HPR——(1.06) 几何增长算例同式）。
func TWR(trades []float64, biggestLoss, f float64) float64 {
	twr := 1.0
	for _, t := range trades {
		h := HPR(t, biggestLoss, f)
		if h <= 0 {
			return 0
		}
		twr *= h
	}
	return twr
}

// GeometricMean 每笔几何均值（(1.05)：G=TWR^(1/n)）。
func GeometricMean(twr float64, n int) float64 {
	if n <= 0 || twr <= 0 {
		return 0
	}
	return math.Pow(twr, 1/float64(n))
}

// OptimalF 遍历 f∈(0,1] 找最大 TWR（原书 loop 法，step 缺省 .001——算例 2:1 币
// 40 赌 TWR=10.55 @f=.25 对拍锚）。
func OptimalF(trades []float64, biggestLoss, step float64) (f, twr float64) {
	if step <= 0 {
		step = 0.001
	}
	for ff := step; ff <= 1.0+1e-12; ff += step {
		if t := TWR(trades, biggestLoss, ff); t > twr {
			twr, f = t, ff
		}
	}
	return
}

// FDollar 每 1 单位须备权益 f$=BiggestLoss/−f（原书 f$——(3.35) Q=W/−f 同构）。
func FDollar(biggestLoss, f float64) float64 {
	if biggestLoss >= 0 || f <= 0 {
		return 0
	}
	return -biggestLoss / f
}

// GAT 几何平均交易美元额（(2.02) 输入对：GAT=(G−1)×f$）。
func GAT(geoMean, fDollar float64) float64 {
	if geoMean <= 0 || fDollar <= 0 {
		return 0
	}
	return (geoMean - 1) * fDollar
}

// Units 单位数 n=f×E/R_unit（(3.34) K=E/Q 等价形——Q=W/−f，W=最大亏损=R_unit）：
// R_unit=1 单位最大可信亏损（族口径——回测最坏单笔/结构出场最坏+滑点，非理论止损距）。
func Units(equity, f, rUnit float64) float64 {
	if equity <= 0 || f <= 0 || rUnit <= 0 {
		return 0
	}
	return equity * f / rUnit
}

// FImplicit 实仓隐含分数 f=n×R_unit/E——shadow 旁路核心读数（建议 n 与实仓对拍锚）。
func FImplicit(units, rUnit, equity float64) float64 {
	if units <= 0 || rUnit <= 0 || equity <= 0 {
		return 0
	}
	return units * rUnit / equity
}

// ThresholdGeometric (2.02) 几何起点阈 T=AAT/GAT×BiggestLoss/−f——
// AAT=算术平均交易（同一 f 下），GAT=几何平均交易；T 之下几何优势未起。
func ThresholdGeometric(aat, gat, biggestLoss, f float64) float64 {
	if aat <= 0 || gat <= 0 || biggestLoss >= 0 || f <= 0 {
		return 0
	}
	return aat / gat * biggestLoss / -f
}

// ConvertedThreshold (2.03) 大本金起局换算 T_conv=EQ+T−BiggestLoss/−f——
// EQ=既有本金；从 EQ 起局的等价几何阈（算例 EQ=400,T=8.24→404.24）。
func ConvertedThreshold(eq, t, biggestLoss, f float64) float64 {
	if eq <= 0 || t <= 0 || biggestLoss >= 0 || f <= 0 {
		return 0
	}
	return eq + t - biggestLoss/(-f)
}

// MarginCapU (8.08) 保证金上限 U=Σf$/(Σmargin$×N)，截顶 1——
// f$=各成分在 f 下每单位须备权益，margin$=各成分保证金；U=可动用资本份额。
func MarginCapU(fDollars, margins []float64) float64 {
	n := len(fDollars)
	if n == 0 || n != len(margins) {
		return 0
	}
	sf, sm := 0.0, 0.0
	for i := range fDollars {
		sf += fDollars[i]
		sm += margins[i]
	}
	if sf <= 0 || sm <= 0 {
		return 0
	}
	return math.Min(sf/(sm*float64(n)), 1)
}

// PortfolioCap 组合上限——取 (8.08) U 与 1/最大成分权重孰低（原书 margin
// constraint 节：weight>1 成分按其权重摊薄 f$，防单成分最大亏损清空活跃权益）。
func PortfolioCap(fDollars, margins, weights []float64) float64 {
	u := MarginCapU(fDollars, margins)
	if u <= 0 {
		return 0
	}
	mw := 1.0
	for _, w := range weights {
		mw = math.Max(mw, w)
	}
	return math.Min(u, 1/mw)
}
