// riskcap_rows.go —— 四维度聚合行函数（venue/币种/保证金/相关性）——
// riskcap.go 拆出（check-lines ≤300 棘轮）：Assess 判定入口留本包主件，
// 行级聚合/对齐算法落此——同包私有函数零导出面变化。
package portcap

import (
	"math"
	"sort"

	"o/internal/platform/evstat"
)

// venueRows venue 维聚合——毛敞口=Σcell.USD（失效情景=全额损失上限，
// 保守向不用净额）；Stale 单元剔除出帽对照计 StaleN。
func venueRows(cells []Cell, nav float64, caps Caps) []VenueRow {
	type acc struct {
		gross float64
		stale int
	}
	m := map[string]*acc{}
	var order []string
	for _, cl := range cells {
		a := m[cl.Venue]
		if a == nil {
			a = &acc{}
			m[cl.Venue] = a
			order = append(order, cl.Venue)
		}
		if cl.Stale {
			a.stale++
			continue
		}
		if !math.IsNaN(cl.USD) {
			a.gross += cl.USD
		}
	}
	out := make([]VenueRow, 0, len(order))
	for _, v := range order {
		a := m[v]
		pct := a.gross / nav
		out = append(out, VenueRow{Venue: v, GrossUSD: a.gross,
			Pct: pct, Over: pct > caps.VenueMaxPct, StaleN: a.stale})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GrossUSD > out[j].GrossUSD })
	return out
}

// coinRows 币种维聚合——净方向跨 venue 合并（spec 测试锚：同币种
// 多 venue 多空相抵后净额对帽）；NaN net 计 UnmeasUSD 不入净额；
// locked 汇总按币种（锁仓溢价在 CoinEff 计）。
func coinRows(cells []Cell, nav float64, tax Taxonomy, caps Caps) []CoinRow {
	type acc struct {
		net, locked, unmeas float64
		venues              map[string]bool
		fresh               int
	}
	m := map[string]*acc{}
	var order []string
	for _, cl := range cells {
		a := m[cl.Coin]
		if a == nil {
			a = &acc{venues: map[string]bool{}}
			m[cl.Coin] = a
			order = append(order, cl.Coin)
		}
		a.venues[cl.Venue] = true
		if cl.Stale {
			continue
		}
		a.fresh++
		if !math.IsNaN(cl.NetUSD) {
			a.net += cl.NetUSD
		} else if !math.IsNaN(cl.USD) {
			a.unmeas += cl.USD
		}
		if !math.IsNaN(cl.LockedUSD) {
			a.locked += cl.LockedUSD
		}
	}
	out := make([]CoinRow, 0, len(order))
	for _, coin := range order {
		a := m[coin]
		cl := coinCluster(coin, a.venues, tax)
		stable := cl == "stable"
		var eff, pct float64
		var over bool
		if a.fresh > 0 {
			eff = CoinEff(a.net, a.locked, caps.LockPremium)
			pct = eff / nav
			over = !stable && pct > caps.CoinMaxPct
		}
		out = append(out, CoinRow{Coin: coin, Cluster: cl, NetUSD: a.net,
			LockedUSD: a.locked, UnmeasUSD: a.unmeas, EffUSD: eff,
			Pct: pct, Over: over, StableCoin: stable})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EffUSD > out[j].EffUSD })
	return out
}

// coinCluster 币种维簇判定——venues 全为 CFD venue→tradfi_cfd
// （CFD 工具身份归 venue 面）；余同 Taxonomy.Cluster 币种规则。
func coinCluster(coin string, venues map[string]bool, tax Taxonomy) string {
	allCFD := len(venues) > 0
	for v := range venues {
		if !tax.CFDVenues[v] {
			allCFD = false
			break
		}
	}
	if allCFD {
		return "tradfi_cfd"
	}
	return tax.Cluster(coin, "")
}

// marginRow 保证金维——U=Σused/Σequity（非 stale 账户）；零有效账户
// →U=NaN 诚实缺（Insufficient 由调用层补记）。
func marginRow(accts []MarginAcct, caps Caps) MarginRow {
	var r MarginRow
	for _, a := range accts {
		if a.Stale {
			r.StaleN++
			continue
		}
		if math.IsNaN(a.EquityUSD) || math.IsNaN(a.UsedUSD) || a.EquityUSD <= 0 {
			continue
		}
		r.NAcct++
		r.EquityUSD += a.EquityUSD
		r.UsedUSD += a.UsedUSD
	}
	if r.NAcct > 0 {
		r.U = r.UsedUSD / r.EquityUSD
		r.Over = r.U > caps.MarginMaxU
	} else {
		r.U = math.NaN()
	}
	return r
}

// corrRows 相关性维——组件对两两 Pearson（date→hpr 对齐取交集日，
// N=交集数<N MinCorrObs→Enough=false Rho=NaN 不编造）；簇标签由
// compCluster 注入（book 层用同一 Taxonoim.Cluster 保单一来源）。
func corrRows(series map[string]map[string]float64,
	compCluster map[string]string, caps Caps) []CorrRow {
	keys := make([]string, 0, len(series))
	for k := range series {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []CorrRow
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			a, b := keys[i], keys[j]
			row := CorrRow{A: a, B: b,
				ClusterA: compCluster[a], ClusterB: compCluster[b]}
			xs, ys := alignHPR(series[a], series[b])
			row.N = len(xs)
			if row.N >= caps.MinCorrObs && len(xs) > 1 {
				row.Rho = evstat.Pearson(xs, ys)
				row.Enough = true
			} else {
				row.Rho = math.NaN()
			}
			out = append(out, row)
		}
	}
	return out
}

// alignHPR 两组件 HPR 序列日期交集对齐——同日配对喂 Pearson；
// 缺日不虚构（交集外丢弃）。
func alignHPR(a, b map[string]float64) ([]float64, []float64) {
	var xs, ys []float64
	for d, va := range a {
		if vb, ok := b[d]; ok && !math.IsNaN(va) && !math.IsNaN(vb) {
			xs = append(xs, va)
			ys = append(ys, vb)
		}
	}
	// map 迭代序不定——Pearson 对序不敏感（协方差对称），无需排序。
	return xs, ys
}
