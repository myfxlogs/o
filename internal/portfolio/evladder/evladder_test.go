package evladder

import (
	"math"
	"testing"
)

// 全阈值注入——包内零字面量，测试同用一组判据值。
var thTest = Thresh{
	MinClosedN: 10, MinEntryDays: 5, MinPaperDays: 10,
	MinRegimes: 2, MinSurvivalD: 60, MinActiveFrac: 0.3,
	WilsonLBReq: 0.5, TStatReq: 1.645,
	UpHoldHours: 48, CostCapLevel: TierPaper,
}

func baseInput() Input {
	return Input{
		Stat: Stat{ClosedN: 30, EntryDays: 20, Wins: 18,
			WilsonLB: 0.55, MeanR: 0.4, TStat: 2.1, NeedN: 25,
			PaperDays: 20, PaperNetUSD: 120},
		Window: Window{ActiveDays: 40, RegimeMask: RegimeUp | RegimeSideways | RegimeDown},
		Time:   Time{SurvivalDays: 90, WindowDays: 90, RetireEvents: 0},
		Cost:   Cost{NetExpect: 0.5, NetPos: true, CostShare: 0.1},
	}
}

func TestLevelL0NoEvidence(t *testing.T) {
	in := Input{}
	lv, rs := Level(in, thTest)
	if lv != 0 || len(rs) == 0 {
		t.Fatalf("empty input want L0, got %d %v", lv, rs)
	}
	// 纸面样本在但净≤0 → 仍 L0
	in.Stat.PaperDays = 20
	in.Stat.PaperNetUSD = -5
	if lv, _ := Level(in, thTest); lv != 0 {
		t.Fatalf("paper net<=0 want L0, got %d", lv)
	}
}

func TestLevelL1PaperPositive(t *testing.T) {
	in := baseInput()
	in.Stat.ClosedN, in.Stat.EntryDays = 3, 2 // 真簿不足
	in.Stat.WilsonLB, in.Stat.TStat = math.NaN(), math.NaN()
	lv, _ := Level(in, thTest)
	if lv != 1 {
		t.Fatalf("paper positive want L1, got %d", lv)
	}
}

func TestLevelL2ThinWindow(t *testing.T) {
	in := baseInput()
	in.Window.RegimeMask = RegimeUp // 单 regime
	lv, _ := Level(in, thTest)
	if lv != 2 {
		t.Fatalf("single regime want L2, got %d", lv)
	}
	// 存活不足同封顶
	in = baseInput()
	in.Time.SurvivalDays = 30
	if lv, _ := Level(in, thTest); lv != 2 {
		t.Fatalf("short survival want L2, got %d", lv)
	}
	// 连续性不足同封顶
	in = baseInput()
	in.Window.ActiveDays = 10 // 10/90=0.11<0.3
	if lv, _ := Level(in, thTest); lv != 2 {
		t.Fatalf("low continuity want L2, got %d", lv)
	}
}

func TestLevelL3WindowOKStatShort(t *testing.T) {
	in := baseInput()
	in.Stat.WilsonLB, in.Stat.TStat = 0.3, 0.8 // 统计未达 L4
	lv, _ := Level(in, thTest)
	if lv != 3 {
		t.Fatalf("window ok stat short want L3, got %d", lv)
	}
	// Wilson 达标但 t 不足 → 仍 L3（双门槛缺一不可）
	in.Stat.TStat = 1.0
	if lv, _ := Level(in, thTest); lv != 3 {
		t.Fatalf("t short want L3, got %d", lv)
	}
}

func TestLevelL4Full(t *testing.T) {
	lv, rs := Level(baseInput(), thTest)
	if lv != 4 || len(rs) != 1 {
		t.Fatalf("full evidence want L4, got %d %v", lv, rs)
	}
}

func TestSuggestMappingAndCostCap(t *testing.T) {
	cases := []struct {
		level int
		want  int
	}{
		{0, TierDormant}, {1, TierPaper}, {2, TierProbe},
		{3, TierLiveSmall}, {4, TierLiveScaled},
	}
	for _, c := range cases {
		if got := Suggest(c.level, baseInput(), thTest); got != c.want {
			t.Fatalf("level %d want tier %d, got %d", c.level, c.want, got)
		}
	}
	// L3+净期望≤0 → 封顶 paper（证据变坏降级向）
	in := baseInput()
	in.Cost.NetExpect, in.Cost.NetPos = -0.2, false
	if got := Suggest(3, in, thTest); got != TierPaper {
		t.Fatalf("negative expectancy want cap paper, got %d", got)
	}
	// L1 净负不封（本来就 paper 档）
	if got := Suggest(1, in, thTest); got != TierPaper {
		t.Fatalf("L1 want paper, got %d", got)
	}
	// NetExpect NaN 不封（无样本不武断）
	in.Cost.NetExpect = math.NaN()
	if got := Suggest(4, in, thTest); got != TierLiveScaled {
		t.Fatalf("NaN expect want live_scaled, got %d", got)
	}
}

func TestNextTierHysteresisAsymmetric(t *testing.T) {
	// 首跑直通
	if got := NextTier(-1, TierLiveSmall, HoldWin{}, thTest); got != TierLiveSmall {
		t.Fatalf("first run want target, got %d", got)
	}
	// 升档须首末帧跨≥UpHoldHours=48h 墙钟（O-70500 裁定）——
	// 同建议 3 帧跨 20min 不得升（旧拍数语义下会放行=病灶实证）。
	if got := NextTier(TierProbe, TierLiveSmall,
		HoldWin{Frames: 3, SpanS: 20 * 60}, thTest); got != TierProbe {
		t.Fatalf("span 20min want hold prev, got %d", got)
	}
	// 跨 50h 得升（帧数=3 注记不作判据——两帧跨 50h 同样放行）。
	if got := NextTier(TierProbe, TierLiveSmall,
		HoldWin{Frames: 3, SpanS: 50 * 3600}, thTest); got != TierLiveSmall {
		t.Fatalf("span 50h want pass, got %d", got)
	}
	if got := NextTier(TierProbe, TierLiveSmall,
		HoldWin{Frames: 2, SpanS: 50 * 3600}, thTest); got != TierLiveSmall {
		t.Fatalf("2 frames span 50h want pass (count=annotation), got %d", got)
	}
	// 恰界 48h 放行（≥ 判据）。
	if got := NextTier(TierProbe, TierLiveSmall,
		HoldWin{Frames: 2, SpanS: 48 * 3600}, thTest); got != TierLiveSmall {
		t.Fatalf("span=48h boundary want pass, got %d", got)
	}
	// 降档单拍即从谏（不对称）
	if got := NextTier(TierLiveSmall, TierProbe, HoldWin{}, thTest); got != TierProbe {
		t.Fatalf("down want immediate, got %d", got)
	}
	// 平级直通
	if got := NextTier(TierProbe, TierProbe, HoldWin{}, thTest); got != TierProbe {
		t.Fatalf("same want pass, got %d", got)
	}
}

func TestTierNamesRoundTrip(t *testing.T) {
	for i := 0; i <= TierLiveScaled; i++ {
		if TierRank(TierName(i)) != i {
			t.Fatalf("tier %d name roundtrip fail: %q", i, TierName(i))
		}
	}
	if TierRank("bogus") != -1 {
		t.Fatal("unknown tier want -1")
	}
}
