package allocshadow

import (
	"math"
	"testing"
)

var tParams = Params{
	W:           [5]float64{0, 0.02, 0.06, 0.15, 0.25},
	MaxRiskFrac: 0.05,
	ClusterMax:  0.40,
	VenueMax:    0.60,
}

// TestSuggestMonotone 证据等级单调性（canonical 验收锚）——同级压缩
// 下 lvl↑→sh↑ 严格保序。
func TestSuggestMonotone(t *testing.T) {
	fams := make([]Fam, 5)
	for i := range fams {
		fams[i] = Fam{Key: "strat:f" + string(rune('a'+i)), Level: i}
	}
	outs := Suggest(fams, 10000, tParams)
	for i := 1; i < len(outs); i++ {
		if !(outs[i].ShouldUSD > outs[i-1].ShouldUSD) {
			t.Fatalf("单调性破 lvl%d sh=%v !> lvl%d sh=%v",
				i, outs[i].ShouldUSD, i-1, outs[i-1].ShouldUSD)
		}
	}
	if outs[0].ShouldUSD != 0 || outs[4].ShouldUSD != 2500 {
		t.Fatalf("权重端点 sh0=%v sh4=%v 期 0/2500",
			outs[0].ShouldUSD, outs[4].ShouldUSD)
	}
}

// TestSuggestChain 五级压束矩阵——每级只压不抬+bnd 标记逐条钉死。
func TestSuggestChain(t *testing.T) {
	p := tParams
	// ① cap 级：w4=2500 超 cap=1000 → 截顶 mark cap。
	out := Suggest([]Fam{{Key: "a", Level: 4, CapUSD: 1000}}, 10000, p)[0]
	if out.ShouldUSD != 1000 || len(out.BoundBy) != 1 || out.BoundBy[0] != "cap" {
		t.Fatalf("cap 级 sh=%v bnd=%v 期 1000/[cap]", out.ShouldUSD, out.BoundBy)
	}
	// ② risk 级：MaxRiskFrac×NAV×UNot/RUnit=.05×10000×50/100=250
	// <base 2500→截顶 mark risk。
	out = Suggest([]Fam{{Key: "a", Level: 4, RUnitUSD: 100, UNotUSD: 50}},
		10000, p)[0]
	if out.ShouldUSD != 250 || len(out.BoundBy) != 1 || out.BoundBy[0] != "risk" {
		t.Fatalf("risk 级 sh=%v bnd=%v 期 250/[risk]", out.ShouldUSD, out.BoundBy)
	}
	// ③ clu 级：两族同簇各 lvl4=2500 合计 5000>0.4×10000=4000
	// →pro-rata 各×0.8=2000 mark clu。
	outs := Suggest([]Fam{
		{Key: "a", Level: 4, Cluster: "coin_BTC"},
		{Key: "b", Level: 4, Cluster: "coin_BTC"},
		{Key: "c", Level: 4, Cluster: "coin_TRX"}, // 异簇不受压
	}, 10000, p)
	if outs[0].ShouldUSD != 2000 || outs[1].ShouldUSD != 2000 ||
		outs[2].ShouldUSD != 2500 {
		t.Fatalf("clu 级 sh=%v,%v,%v 期 2000,2000,2500",
			outs[0].ShouldUSD, outs[1].ShouldUSD, outs[2].ShouldUSD)
	}
	if len(outs[0].BoundBy) != 1 || outs[0].BoundBy[0] != "clu" ||
		len(outs[2].BoundBy) != 0 {
		t.Fatalf("clu bnd=%v,%v 期 [clu],[]", outs[0].BoundBy, outs[2].BoundBy)
	}
	// ④ ven 级：两族同 venue 合计 5000>0.6×10000=6000?否——调小
	// venue 帽压测：VenueMax=0.3→3000<5000 pro-rata 各 1500 mark ven。
	p2 := tParams
	p2.VenueMax = 0.3
	outs = Suggest([]Fam{
		{Key: "a", Level: 4, Venues: []string{"okx"}},
		{Key: "b", Level: 4, Venues: []string{"okx"}},
	}, 10000, p2)
	if outs[0].ShouldUSD != 1500 || outs[1].ShouldUSD != 1500 {
		t.Fatalf("ven 级 sh=%v,%v 期 1500,1500",
			outs[0].ShouldUSD, outs[1].ShouldUSD)
	}
	// ⑤ 级序复合：cap 先压至 1000 再 risk 压至 250——bnd=[cap,risk]
	// 应用序如实（先压值仍被后级再压——只压不抬链证据）。
	out = Suggest([]Fam{{Key: "a", Level: 4, CapUSD: 1000,
		RUnitUSD: 100, UNotUSD: 50}}, 10000, p)[0]
	if out.ShouldUSD != 250 || len(out.BoundBy) != 2 ||
		out.BoundBy[0] != "cap" || out.BoundBy[1] != "risk" {
		t.Fatalf("复合链 sh=%v bnd=%v 期 250/[cap risk]",
			out.ShouldUSD, out.BoundBy)
	}
	// 多 venue 族均摊口径：族 b 两 venue 各摊一半计入帽。
	outs = Suggest([]Fam{
		{Key: "a", Level: 4, Venues: []string{"okx"}},
		{Key: "b", Level: 4, Venues: []string{"okx", "bybit"}},
	}, 10000, tParams)
	if len(outs) != 2 || outs[1].ShouldUSD != 2500 {
		t.Fatalf("多 venue 均摊 sh=%v 期 2500（合计 3750<6000 不压）",
			outs[1].ShouldUSD)
	}
}

// TestSuggestDegrade 降级词表——缺口如实缺不编值。
func TestSuggestDegrade(t *testing.T) {
	// lvl=-1（帧缺段）→sh=0。
	if sh := Suggest([]Fam{{Key: "a", Level: -1}}, 10000, tParams)[0].ShouldUSD; sh != 0 {
		t.Fatalf("lvl=-1 sh=%v 期 0", sh)
	}
	// nav≤0→全族 sh=0（无分母不虚构分配）。
	outs := Suggest([]Fam{{Key: "a", Level: 4}, {Key: "b", Level: 2}},
		0, tParams)
	if outs[0].ShouldUSD != 0 || outs[1].ShouldUSD != 0 {
		t.Fatalf("nav=0 sh=%v,%v 期 0,0", outs[0].ShouldUSD, outs[1].ShouldUSD)
	}
	if sh := Suggest([]Fam{{Key: "a", Level: 4}}, math.NaN(),
		tParams)[0].ShouldUSD; sh != 0 {
		t.Fatalf("nav=nan sh=%v 期 0", sh)
	}
	// cap NaN/≤0=不封顶；runit≤0=risk 级豁免不编值。
	out := Suggest([]Fam{{Key: "a", Level: 4, CapUSD: math.NaN(),
		RUnitUSD: 0, UNotUSD: 50}}, 10000, tParams)[0]
	if out.ShouldUSD != 2500 || len(out.BoundBy) != 0 {
		t.Fatalf("豁免面 sh=%v bnd=%v 期 2500/[]", out.ShouldUSD, out.BoundBy)
	}
	// 未登记 lvl=9→无证据保守向 sh=0（不编档）。
	if sh := Suggest([]Fam{{Key: "a", Level: 9}}, 10000,
		tParams)[0].ShouldUSD; sh != 0 {
		t.Fatalf("lvl=9 sh=%v 期 0", sh)
	}
}

// TestSuggestOnlyCompress 单调性结构锚——任一级约束加入不抬升
// 应配（每级只压不抬的全局不变式）。
func TestSuggestOnlyCompress(t *testing.T) {
	base := []Fam{{Key: "a", Level: 4}, {Key: "b", Level: 3}}
	free := Suggest(base, 10000, tParams)
	cons := Suggest([]Fam{
		{Key: "a", Level: 4, CapUSD: 100, RUnitUSD: 10, UNotUSD: 10,
			Cluster: "x", Venues: []string{"okx"}},
		{Key: "b", Level: 3, Cluster: "x", Venues: []string{"okx"}},
	}, 10000, tParams)
	for i := range free {
		if cons[i].ShouldUSD > free[i].ShouldUSD {
			t.Fatalf("约束加入抬升 %s %v→%v", free[i].Key,
				free[i].ShouldUSD, cons[i].ShouldUSD)
		}
	}
}

// TestRank 榜序——|d| 降序、NaN 实配排尾、差同 key 定排。
func TestRank(t *testing.T) {
	outs := []Out{{Key: "a"}, {Key: "b"}, {Key: "c"}, {Key: "d"}}
	got := Rank(outs, map[string]float64{
		"a": 5, "b": -30, "c": math.NaN(), "d": 5})
	want := []string{"b", "a", "d", "c"} // 30>5>5(key序)>NaN尾
	for i, o := range got {
		if o.Key != want[i] {
			t.Fatalf("rank[%d]=%s 期 %s", i, o.Key, want[i])
		}
	}
}
