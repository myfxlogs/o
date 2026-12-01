// age.go —— O-52777 信号龄件（单次入场律——信号=状态非事件）：
// momZ 判词窗计算（与龄回溯窗同源防漂）+signalAge 期龄回溯。
package dirmom

import "math"

// momZ 末 lookback+1 根收盘窗的动量 z 分（sigma 病态/不足=ok=false——
// 旧码逐位等值：rets=ln(c_i/c_{i-1}) 全窗、σ=样本标准差、mom=ln(末/首)、
// z=mom/(σ·√lookback)）。O-52777：判词窗与龄回溯窗共用一式（同源防漂）。
func momZ(cl []float64, lookback int) (z, sigma, mom float64, ok bool) {
	n := len(cl)
	if n < lookback+1 {
		return 0, 0, 0, false
	}
	rets := make([]float64, 0, n-1)
	for i := 1; i < n; i++ {
		rets = append(rets, math.Log(cl[i]/cl[i-1]))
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
	sigma = math.Sqrt(sd / float64(len(rets)-1))
	if sigma <= 0 {
		return 0, 0, 0, false
	}
	mom = math.Log(cl[n-1] / cl[0])
	return mom / (sigma * math.Sqrt(float64(lookback))), sigma, mom, true
}

// signalAge 信号期龄（O-52777 单次入场律——信号=状态非事件）：
// 当前棒信号成立（|z|≥zEntry）时，向前逐棒以同式重算「以该棒为末棒的
// 窗口 z_k」，连续满足 sign(z_k)=sign(z)∧|z_k|≥zEntry 的棒数（含当前
// 棒≥1）；信号不成立=age 0。向前一棒都算不了（棒数不足/σ病态）→
// known=false（龄不可证=保守不放行——起提案须 known∧age≤onset_max）。
func signalAge(cl []float64, lookback int, z, zEntry float64) (age int, known bool) {
	if math.Abs(z) < zEntry {
		return 0, true
	}
	n := len(cl)
	sign := math.Signbit(z)
	for k := 0; ; k++ {
		end := n - k // 窗口 [end-lookback-1, end)
		if end-lookback-1 < 0 {
			return age, false // 向前棒算不了=龄不可证
		}
		zk, _, _, ok := momZ(cl[end-lookback-1:end], lookback)
		if !ok {
			return age, false // σ病态窗算不了=龄不可证
		}
		if math.Signbit(zk) != sign || math.Abs(zk) < zEntry {
			return age, true // 信号期起点已证=龄可证
		}
		age++
	}
}
