// riskcap_note.go —— 组合风险帽量表文面（工单O-54610）。
// 机读契约：段=「k=v …」空格分字段，段间「 | 」分隔，行首
// 「v=<fp>」指纹（gaugeDue 同纹抑闸复用）。超帽只记账——文面
// 如实标 over=1 但零动作字段（shadow 纯度由结构保证）。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"o/internal/portfolio/portcap"
)

// rcpNote 全行文面——v=指纹 + nav/venue/coin/margin/corr/insuff 段。
func rcpNote(fp string, r portcap.Report) string {
	var segs []string
	segs = append(segs, fmt.Sprintf("nav=%s over=%d", rcpF(r.NAVUSD), r.OverN))
	for _, v := range r.Venue {
		segs = append(segs, fmt.Sprintf("ven=%s g=%s p=%s%s%s",
			v.Venue, rcpF(v.GrossUSD), rcpF(v.Pct),
			rcpOver(v.Over), rcpStale(v.StaleN)))
	}
	for _, cn := range r.Coin {
		stable := ""
		if cn.StableCoin {
			stable = ",stable"
		}
		segs = append(segs, fmt.Sprintf("cny=%s[%s] net=%s lck=%s unm=%s eff=%s p=%s%s%s",
			cn.Coin, cn.Cluster, rcpF(cn.NetUSD), rcpF(cn.LockedUSD),
			rcpF(cn.UnmeasUSD), rcpF(cn.EffUSD), rcpF(cn.Pct),
			rcpOver(cn.Over && !cn.StableCoin), stable))
	}
	segs = append(segs, fmt.Sprintf("mgn u=%s eq=%s used=%s n=%d stale=%d%s",
		rcpF(r.Margin.U), rcpF(r.Margin.EquityUSD), rcpF(r.Margin.UsedUSD),
		r.Margin.NAcct, r.Margin.StaleN, rcpOver(r.Margin.Over)))
	segs = append(segs, rcpCorrSeg(r.Corr))
	if len(r.Insufficient) > 0 {
		segs = append(segs, "insuff="+strings.Join(r.Insufficient, ","))
	}
	return "v=" + fp + " " + strings.Join(segs, " | ")
}

// rcpOver/rcpStale 标志段后缀（机读单字——over=1 超帽记账位）。
func rcpOver(b bool) string {
	if b {
		return ",over"
	}
	return ""
}

func rcpStale(n int) string {
	if n > 0 {
		return fmt.Sprintf(",stale=%d", n)
	}
	return ""
}

// rcpCorrSeg 相关性段——聚合读数：有效对数/不足对数/最高 |rho|
// 对（含簇标签——BTC 网格簇内相关=簇内对命中即见）。
func rcpCorrSeg(rows []portcap.CorrRow) string {
	var okN, badN int
	type pair struct {
		name string
		rho  float64
	}
	var top []pair
	for _, p := range rows {
		if !p.Enough {
			badN++
			continue
		}
		okN++
		if !math.IsNaN(p.Rho) {
			top = append(top, pair{name: p.A + "x" + p.B + "[" + p.ClusterA + "]",
				rho: math.Abs(p.Rho)})
		}
	}
	sort.Slice(top, func(i, j int) bool { return top[i].rho > top[j].rho })
	var b strings.Builder
	fmt.Fprintf(&b, "cor ok=%d bad=%d", okN, badN)
	for i := 0; i < len(top) && i < 3; i++ {
		fmt.Fprintf(&b, " %s=%s", top[i].name, rcpF(top[i].rho))
	}
	return b.String()
}
