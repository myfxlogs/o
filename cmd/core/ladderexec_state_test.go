// ladderexec_state_test.go —— 七档状态机纯函数桩测（工单O-70510
// C2 验收锚：升档/降档对称/封顶律/冷却/退役/复活/帧缺段全谱）。
package main

import (
	"math"
	"testing"
)

const lxProbeUSD = 50.0

func lxB() lxBounds { return lxBounds{} }

func TestLxEffTierCap(t *testing.T) {
	// 封顶律——lvl≤2 永≤probe(2)；lvl=3→≤live_small(3)；lvl≥4→≤4。
	cases := []struct{ sug, lvl, want int }{
		{4, 0, 2}, {4, 2, 2}, {4, 3, 3}, {4, 4, 4},
		{3, 1, 2}, {2, 0, 2}, {0, 4, 0}, {-1, 4, 0},
	}
	for _, c := range cases {
		if got := lxEffTier(c.sug, c.lvl); got != c.want {
			t.Fatalf("effTier(sug=%d,lvl=%d)=%d want %d", c.sug, c.lvl, got, c.want)
		}
	}
}

func TestLxCapUSD(t *testing.T) {
	// sub-live 三档同封顶 probeUSD——alloc/risk 界仍压（只压不抬）。
	for _, tier := range []int{0, 1, 2} {
		cap, ref := lxCapUSD(tier, lxProbeUSD, lxB(), false)
		if ref != "" || cap != lxProbeUSD {
			t.Fatalf("tier=%d cap=%.2f ref=%q want %.2f/''", tier, cap, ref, lxProbeUSD)
		}
	}
	// live 档——should 缺席升向拒/降向兜底 probeUSD。
	if _, ref := lxCapUSD(3, lxProbeUSD, lxB(), true); ref != "should_missing" {
		t.Fatalf("live+should缺 升向 ref=%q want should_missing", ref)
	}
	cap, ref := lxCapUSD(3, lxProbeUSD, lxB(), false)
	if ref != "" || cap != lxProbeUSD {
		t.Fatalf("live+should缺 降向 cap=%.2f ref=%q want %.2f/''", cap, ref, lxProbeUSD)
	}
	// live 档——should 在=应配；alloc/risk 界取小压。
	b := lxBounds{ShouldUSD: 200, ShouldOK: true, AllocCapUSD: 80, AllocOK: true,
		RiskcapUSD: 150, RiskOK: true}
	cap, _ = lxCapUSD(3, lxProbeUSD, b, true)
	if cap != 80 {
		t.Fatalf("live cap=%.2f want 80（alloc 界取小）", cap)
	}
	b.RiskOK = false // risk 缺席=豁免不编值
	cap, _ = lxCapUSD(3, lxProbeUSD, b, true)
	if cap != 80 {
		t.Fatalf("risk豁免 cap=%.2f want 80", cap)
	}
	b.AllocOK = false // alloc 亦缺席→should 定值
	cap, _ = lxCapUSD(4, lxProbeUSD, b, true)
	if cap != 200 {
		t.Fatalf("双豁免 cap=%.2f want 200（should 定值）", cap)
	}
	// should=0 在=应配零→cap=0（分配器判零=停开仓合法值）。
	b2 := lxBounds{ShouldUSD: 0, ShouldOK: true}
	cap, _ = lxCapUSD(3, lxProbeUSD, b2, true)
	if cap != 0 {
		t.Fatalf("should=0 cap=%.2f want 0", cap)
	}
	// NaN/负→非负界归零；should=NaN 升向=拒（无分母不编值）、
	// 降向=probeUSD 兜底收紧。
	b3 := lxBounds{ShouldUSD: math.NaN(), ShouldOK: true}
	if _, ref := lxCapUSD(3, lxProbeUSD, b3, true); ref != "should_missing" {
		t.Fatalf("should=NaN 升向 ref=%q want should_missing", ref)
	}
	cap, _ = lxCapUSD(3, lxProbeUSD, b3, false)
	if cap != lxProbeUSD {
		t.Fatalf("should=NaN 降向 cap=%.2f want probe 兜底 %.2f", cap, lxProbeUSD)
	}
}

func TestLxNextFirstSeen(t *testing.T) {
	now := int64(1_700_000_000)
	// 首见 dormant（sug=0,lvl=0→eff=0）→ dormant+probe 帽。
	d := lxNext("", 0, 0, 0, false, now, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxDormant || d.Act != lxActHold || d.CapUSD != lxProbeUSD {
		t.Fatalf("first dormant: %+v", d)
	}
	// 首见 probe → probe+probe 帽。
	d = lxNext("", 0, 2, 3, false, now, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxProbe || d.CapUSD != lxProbeUSD {
		t.Fatalf("first probe: %+v", d)
	}
	// 首见 live_small+should 在 → live_small+应配帽。
	b := lxBounds{ShouldUSD: 300, ShouldOK: true}
	d = lxNext("", 0, 3, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != lxLiveSmall || d.CapUSD != 300 {
		t.Fatalf("first live_small: %+v", d)
	}
	// 首见 live_small+should 缺 → 升档拒落 dormant+probe 帽。
	d = lxNext("", 0, 3, 4, false, now, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxDormant || d.Act != lxActRefuse || d.Why != "should_missing" ||
		d.CapUSD != lxProbeUSD {
		t.Fatalf("first live refuse: %+v", d)
	}
}

func TestLxNextUpDownCooling(t *testing.T) {
	now := int64(1_700_000_000)
	b := lxBounds{ShouldUSD: 300, ShouldOK: true}
	// probe→live_small 升档（should 在）。
	d := lxNext(lxProbe, now-100, 3, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != lxLiveSmall || d.Act != lxActUp || d.CapUSD != 300 {
		t.Fatalf("up: %+v", d)
	}
	// live_small→probe 降档（sug=2=probe）→cooling:probe+帽即收紧 probeUSD。
	d = lxNext(lxLiveSmall, now-100, 2, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != "cooling:probe" || d.Act != lxActDown || d.CapUSD != lxProbeUSD {
		t.Fatalf("dn: %+v", d)
	}
	// cooling 中 dwell 未满+证据回升→hold 冻结（升档等窗）。
	d = lxNext("cooling:probe", now-100, 3, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != "cooling:probe" || d.Act != lxActHold {
		t.Fatalf("cooling hold: %+v", d)
	}
	// cooling 中 dwell 满→采纳 sugEff 全量。
	d = lxNext("cooling:probe", now-90000, 3, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != lxLiveSmall || d.CapUSD != 300 {
		t.Fatalf("cooldown done: %+v", d)
	}
	// cooling 中再降→即收紧重算起点。
	d = lxNext("cooling:probe", now-100, 0, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != "cooling:dormant" || d.Act != lxActDown {
		t.Fatalf("cooling further dn: %+v", d)
	}
	// 平档 cap 随三线漂移重算。
	b2 := lxBounds{ShouldUSD: 500, ShouldOK: true}
	d = lxNext(lxLiveSmall, now-100, 3, 4, false, now, lxProbeUSD, 86400, 86400*30, b2)
	if d.Next != lxLiveSmall || d.Act != lxActHold || d.CapUSD != 500 {
		t.Fatalf("same tier drift: %+v", d)
	}
}

func TestLxNextKillRetireRevive(t *testing.T) {
	now := int64(1_700_000_000)
	// gate.kill 真=retired 恒态压过一切（含 live sug）。
	d := lxNext(lxLiveSmall, now-100, 4, 4, true, now, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxRetired || d.Act != lxActKill || d.CapUSD != 0 {
		t.Fatalf("kill dominance: %+v", d)
	}
	// dormant 滞留满退役窗→retired。
	d = lxNext(lxDormant, now-86400*31, 0, 0, false, now, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxRetired || d.Act != lxActKill || d.Why != "dormant_retire" {
		t.Fatalf("dormant retire: %+v", d)
	}
	// dormant 未满窗→hold。
	d = lxNext(lxDormant, now-86400*10, 0, 0, false, now, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxDormant {
		t.Fatalf("dormant hold: %+v", d)
	}
	// retired+kill 未清→hold（复活须人工清闸）。
	d = lxNext(lxRetired, now-100, 4, 4, true, now, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxRetired {
		t.Fatalf("retired kill hold: %+v", d)
	}
	// retired+kill 清+sug≥probe→复活归档（should 在）。
	b := lxBounds{ShouldUSD: 300, ShouldOK: true}
	d = lxNext(lxRetired, now-100, 3, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != lxLiveSmall || d.Act != lxActRevive || d.CapUSD != 300 {
		t.Fatalf("revive: %+v", d)
	}
	// retired+kill 清+sug<probe→hold retired。
	d = lxNext(lxRetired, now-100, 1, 4, false, now, lxProbeUSD, 86400, 86400*30, b)
	if d.Next != lxRetired || d.Act != lxActHold {
		t.Fatalf("retired hold weak ev: %+v", d)
	}
}

func TestLxNextFrameAbsent(t *testing.T) {
	d := lxNext(lxLiveSmall, 123, -1, 0, false, 999, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != lxLiveSmall || d.Act != lxActHold || d.Why != "frame_absent" {
		t.Fatalf("frame absent: %+v", d)
	}
	if !math.IsNaN(d.CapUSD) {
		t.Fatalf("frame absent cap=%.2f want NaN 保原帽哨兵", d.CapUSD)
	}
	// 帧缺段+cooling 编码原样保（持档不丢）。
	d = lxNext("cooling:probe", 123, -1, 0, false, 999, lxProbeUSD, 86400, 86400*30, lxB())
	if d.Next != "cooling:probe" {
		t.Fatalf("frame absent cooling: %+v", d)
	}
}

func TestLxParseStateRoundTrip(t *testing.T) {
	for _, s := range []string{lxDormant, lxPaper, lxProbe, lxLiveSmall, lxLiveScaled,
		lxRetired, "cooling:dormant", "cooling:live_scaled"} {
		name, hr, ok := lxParseState(s)
		if !ok {
			t.Fatalf("parse %q fail", s)
		}
		got := lxStateString(name, hr)
		if name == lxCooling {
			if got != s {
				t.Fatalf("roundtrip %q→%q", s, got)
			}
		} else if got != name {
			t.Fatalf("state %q→%q", s, got)
		}
	}
	for _, bad := range []string{"", "cooling", "cooling:", "bogus", "cooling:bogus"} {
		if _, _, ok := lxParseState(bad); ok {
			t.Fatalf("parse %q 应拒", bad)
		}
	}
}
