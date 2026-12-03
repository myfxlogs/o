// Package allocshadow —— shadow 组合分配器纯函数包（工单O-60750
// 波次二 D2 canonical 执行面——docs/designs/allocator-shadow.md
// 钦定五级约束链唯一径）。
//
// 硬边界（spec 禁线）：
//   - 纯度量——应配建议帧读数，零执行零钱径零配置回写（消费归
//     裁定链；建议≠动作，包内无任何动作方法）。
//   - 缺口如实标不虚构：lvl=-1→w=0 不给应配；run/unot/cap 非正或
//     NaN→该级豁免不编值；NAV≤0→全族 sh=0。
//   - 全权重/帽值=Params 注入——包内零判据字面量零名单字面量。
//   - 五级链每级只压不抬——单调性结构保证（证据↑→应配↑在同级
//     压缩下保序；压缩级均为 ≤1 乘性因子）。
package allocshadow

import (
	"math"
	"sort"
)

// Fam 单族输入——Key 机读族键；Level=证据等级 0..4（-1=无证据/
// 帧缺段→w=0）；RUnitUSD/UNotUSD=风险单位维（>0 才有 risk 级）；
// CapUSD=容量维 USD（NaN/≤0=不封顶）；Cluster=相关性簇名
// （""=独簇免 clu 级）；Venues=实配 venue 集（空=venue 级豁免）。
type Fam struct {
	Key      string
	Level    int
	RUnitUSD float64
	UNotUSD  float64
	CapUSD   float64
	Cluster  string
	Venues   []string
}

// Params 全权重/帽值注入面——W[0..4]=各级 NAV 权重（应单调非降，
// 注入方 canonical 缺省保证）；MaxRiskFrac=单族最大可信亏损占
// NAV 比（risk 级反解帽）；ClusterMaxPct=同簇合计/NAV 帽；
// VenueMaxPct=同 venue 均摊合计/NAV 帽（riskcap.venue.max_pct 同源）。
type Params struct {
	W           [5]float64
	MaxRiskFrac float64
	ClusterMax  float64
	VenueMax    float64
}

// Out 单族应配产出——ShouldUSD=五级链末端值；BoundBy=实际生效
// 压缩级序（cap/risk/clu/ven 应用序——空=全豁免）。
type Out struct {
	Key       string
	Level     int
	ShouldUSD float64
	BoundBy   []string
}

// Suggest 五级约束链——依序 base→cap→risk→clu→ven（每级只压不抬）。
// nav≤0→全族 sh=0（无分母不虚构分配）；返回序=输入序保序。
func Suggest(fams []Fam, nav float64, p Params) []Out {
	out := make([]Out, len(fams))
	if nav <= 0 || math.IsNaN(nav) {
		for i, f := range fams {
			out[i] = Out{Key: f.Key, Level: f.Level}
		}
		return out
	}
	sh := make([]float64, len(fams))
	bound := make([][]string, len(fams))
	mark := func(i int, tag string) { bound[i] = append(bound[i], tag) }

	// ①②③ 族级界——base=权重×NAV；cap/risk 各自只压不抬。
	for i, f := range fams {
		lvl := f.Level
		if lvl < 0 || lvl > 4 {
			lvl = -1 // 未登记级=无证据保守向（不编档）
		}
		if lvl < 0 {
			continue // 无证据→sh=0（w 无负档不虚构基线）
		}
		v := nav * p.W[lvl]
		if f.CapUSD > 0 && !math.IsNaN(f.CapUSD) && v > f.CapUSD {
			v = f.CapUSD
			mark(i, "cap")
		}
		if f.RUnitUSD > 0 && f.UNotUSD > 0 {
			if cap2 := p.MaxRiskFrac * nav * f.UNotUSD / f.RUnitUSD; v > cap2 {
				v = cap2
				mark(i, "risk")
			}
		}
		sh[i] = v
	}

	// ④ cluster 级——同簇合计超帽→簇内 pro-rata。
	clu := map[string][]int{}
	for i, f := range fams {
		if f.Cluster != "" && sh[i] > 0 {
			clu[f.Cluster] = append(clu[f.Cluster], i)
		}
	}
	for _, idx := range clu {
		var sum float64
		for _, i := range idx {
			sum += sh[i]
		}
		capUSD := p.ClusterMax * nav
		if capUSD > 0 && sum > capUSD {
			for _, i := range idx {
				sh[i] *= capUSD / sum
				mark(i, "clu")
			}
		}
	}

	// ⑤ venue 级——应配均摊到各 venue 计帽（多 venue 族中性保守
	// 口径）；单 venue 合计超帽→分摊族 pro-rata。
	ven := map[string][]int{}
	for i, f := range fams {
		if sh[i] <= 0 {
			continue
		}
		for _, v := range f.Venues {
			ven[v] = append(ven[v], i)
		}
	}
	for _, idx := range ven {
		var sum float64
		for _, i := range idx {
			sum += sh[i] / float64(len(fams[i].Venues))
		}
		capUSD := p.VenueMax * nav
		if capUSD > 0 && sum > capUSD {
			for _, i := range idx {
				sh[i] *= capUSD / sum
				mark(i, "ven")
			}
		}
	}

	for i, f := range fams {
		out[i] = Out{Key: f.Key, Level: f.Level, ShouldUSD: sh[i], BoundBy: bound[i]}
	}
	return out
}

// Rank 族段榜序——|diff| 降序（超配/欠配榜）；差同按 key 定排防漂移。
// diffs=应配−实配（NaN 实配=如实缺——排榜尾不虚构序位）。
func Rank(outs []Out, diffs map[string]float64) []Out {
	cp := append([]Out(nil), outs...)
	sort.SliceStable(cp, func(i, j int) bool {
		di, dj := math.Abs(diffs[cp[i].Key]), math.Abs(diffs[cp[j].Key])
		ni, nj := math.IsNaN(diffs[cp[i].Key]), math.IsNaN(diffs[cp[j].Key])
		if ni != nj {
			return nj // NaN 实配排榜尾
		}
		if di == dj {
			return cp[i].Key < cp[j].Key
		}
		return di > dj
	})
	return cp
}
