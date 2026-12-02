// eval.go —— 评估数学核（纯函数件：Donchian60/20 态机+回放统计+证据
// 载荷；run.go 持拍面，persist.go 持落表面——行棘轮同 dirtrend 拆件径）。
package goldtr

import (
	"math"
	"time"
)

const wilsonZ = 1.96 // Wilson 95% 下界 z（dirtrend 同钦定值）

// card 一 inst 一拍评估中间件（态机输出+判词+证据载荷）。
type card struct {
	inst, sig, opp, verdict, reason  string
	n, wins, age                     int
	phat, lb                         float64
	sigmaD, sigmaAnn, eD, meanHold   float64
	grossAPR, netAPR                 float64
	entryHi, entryLo, exitHi, exitLo float64
	bars                             int
	lastTs                           time.Time
}

// channel Donchian 通道=max/min（win 非空——调用侧结构保证）。
func channel(win []float64) (hi, lo float64) {
	hi, lo = win[0], win[0]
	for _, v := range win[1:] {
		if v > hi {
			hi = v
		}
		if v < lo {
			lo = v
		}
	}
	return hi, lo
}

// wilsonLB Wilson score 下界（dirtrend 同式）。
func wilsonLB(wins, n int, z float64) float64 {
	if n <= 0 {
		return 0
	}
	p := float64(wins) / float64(n)
	zn := z * z / float64(n)
	denom := 1 + zn
	center := (p + zn/2) / denom
	half := z * math.Sqrt(p*(1-p)/float64(n)+z*z/(4*float64(n)*float64(n))) / denom
	lb := center - half
	if lb < 0 {
		return 0
	}
	return lb
}

// breakoutAt i 棒是否 60 日新高/新低收破（通道不含当棒）。
func breakout(cl []float64, i, lb int, long bool) bool {
	h, l := channel(cl[i-lb : i])
	if long {
		return cl[i] > h
	}
	return cl[i] < l
}

// exitAt i 棒是否反向 20 日收破（long 题殁=收破前 20 日最低；short 反之）。
func exitAt(cl []float64, i, lb int, long bool) bool {
	h, l := channel(cl[i-lb : i])
	if long {
		return cl[i] < l
	}
	return cl[i] > h
}

// thesisOf 态机：自末棒回扫，先遇入场破=在题（age=距破棒数），
// 先遇出场破∨回溯尽=题殁（long=true 查多题，false 查空题）。
// age=-1=题殁；age≥0=在题且距最近入场破 age 棒。
func thesisOf(cl []float64, entryLB, exitLB int, long bool) (age int) {
	n := len(cl)
	for i := n - 1; i >= entryLB; i-- {
		if breakout(cl, i, entryLB, long) {
			return n - 1 - i
		}
		if exitAt(cl, i, exitLB, long) {
			return -1
		}
	}
	return -1
}

// replayTrades 回放窗全程模拟 60/20 往返（入场=收破 60 通道、出场=
// 反向收破 20 通道；多单 sign=+1 空单 −1；窗尾未平仓不计——已实现腿
// 序列口径）。obs=逐笔 log 收益（多向正号，空向取负），holds=持仓天数。
func replayTrades(cl []float64, entryLB, exitLB int) (obs []float64, holds []float64) {
	n := len(cl)
	pos, entryPx, entryI := 0, 0.0, 0
	for i := entryLB; i < n; i++ {
		if pos == 0 {
			if breakout(cl, i, entryLB, true) {
				pos, entryPx, entryI = 1, cl[i], i
			} else if breakout(cl, i, entryLB, false) {
				pos, entryPx, entryI = -1, cl[i], i
			}
			continue
		}
		if exitAt(cl, i, exitLB, pos == 1) {
			obs = append(obs, float64(pos)*math.Log(cl[i]/entryPx))
			holds = append(holds, float64(i-entryI))
			pos = 0
		}
	}
	return obs, holds
}

// evalCard 单 inst 态机+判词（纯函数——cl=末 n 根确认棒收盘正序，
// n≥entryLB+replay+1；NaN/病态 fail-closed 落真因非穿透 proposed）。
func evalCard(inst string, cl []float64, lastTs time.Time, p Params) card {
	n := len(cl)
	c := card{inst: inst, sig: "no_thesis", bars: n, lastTs: lastTs,
		verdict: "rejected", reason: "no_thesis", age: -1}
	rets := make([]float64, 0, n-1)
	for j := 1; j < n; j++ {
		rets = append(rets, math.Log(cl[j]/cl[j-1]))
	}
	var mean float64
	for _, x := range rets {
		mean += x
	}
	mean /= float64(len(rets))
	var sd float64
	for _, x := range rets {
		sd += (x - mean) * (x - mean)
	}
	c.sigmaD = math.Sqrt(sd / float64(len(rets)-1))
	c.sigmaAnn = c.sigmaD * math.Sqrt(365)

	// 今棒通道快照（证据面——末棒不入通道）。
	c.entryHi, c.entryLo = channel(cl[n-1-p.EntryLB : n-1])
	c.exitHi, c.exitLo = channel(cl[n-1-p.ExitLB : n-1])

	// 态机：多题先查，殁则查空题（同棒互斥——60 破与 20 反破不同棒成立）。
	if age := thesisOf(cl, p.EntryLB, p.ExitLB, true); age >= 0 {
		c.sig, c.opp, c.age = "long_perp", "short_perp", age
	} else if age := thesisOf(cl, p.EntryLB, p.ExitLB, false); age >= 0 {
		c.sig, c.opp, c.age = "short_perp", "long_perp", age
	}

	// 回放统计：60/20 全程往返（多空同构合并——obs 与 holds 同位）。
	obs, holds := replayTrades(cl, p.EntryLB, p.ExitLB)
	c.n = len(obs)
	var sumR, sumH float64
	for k, o := range obs {
		sumR += o
		sumH += holds[k]
		if o > 0 {
			c.wins++
		}
	}
	if c.n > 0 {
		c.phat = float64(c.wins) / float64(c.n)
		c.lb = wilsonLB(c.wins, c.n, wilsonZ)
		c.meanHold = sumH / float64(c.n)
		if c.meanHold > 0 {
			c.eD = sumR / sumH // 日均对数收益（逐笔和/持仓日和）
		}
	}
	c.grossAPR = c.eD * 365
	c.netAPR = (c.eD - p.FrictionRT/p.HoldDays) * 365

	switch {
	case c.sig == "no_thesis":
		// 已置 rejected/no_thesis——双向信念同殁。
	case c.n < p.MinSamples:
		c.reason = "thin_samples"
	case !(c.lb >= p.WinrateLB):
		c.reason = "lb_weak"
	case !(c.netAPR >= p.MinNetAPR):
		c.reason = "net_thin"
	case !(c.sigmaD > 0):
		c.reason = "sigma_zero"
	default:
		c.verdict, c.reason = "proposed", ""
	}
	return c
}
