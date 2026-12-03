package allocin

import (
	"fmt"
	"math"
	"testing"
)

// dateHPR 生成 date→hpr 序列（d00..dNN 键——对齐只须键一致；
// v0/v1 交替保方差非零——常数列 Pearson 无定义）。
func dateHPR(n int, v float64) map[string]float64 {
	out := map[string]float64{}
	for i := 0; i < n; i++ {
		out[fmt.Sprintf("d%02d", i)] = v * float64(i%3+1)
	}
	return out
}

func fullIn() In {
	return In{
		Key: "strat:grid_1d", Act: 3,
		NetMean: 0.012, NetUnit: "pct_day", NetN: 20, NetDenom: 1000,
		RUnitUSD: 50, UnitNotionalUSD: 100, ResolveSrc: "fam_key",
		CapUSD: 50000, CapVol24h: 5e6, CapMethod: "vol_participation",
		CorrCluster: "coin_BTC", CorrSelf: []string{"bot:1"},
		CorrAll: map[string]map[string]float64{
			"bot:1": dateHPR(15, 0.01), "cmc:9": dateHPR(15, -0.005),
		}, CorrMinObs: 10,
		LiqExitDays: 0, LiqExitCostBps: 10, LiqMethod: "const_exit",
		CostNet: 120, CostGross: 150, CostUnit: "usd", CostWindow: 30,
	}
}

func TestAssembleAllOK(t *testing.T) {
	c := Assemble(fullIn())
	for name, q := range map[string]string{
		"net": c.Net.Quality, "risk": c.Risk.Quality, "cap": c.Cap.Quality,
		"corr": c.Corr.Quality, "liq": c.Liq.Quality, "cost": c.Cost.Quality,
	} {
		if q != QOK {
			t.Fatalf("%s quality=%s want ok", name, q)
		}
	}
	if c.Corr.MaxAbsRho <= 0 || c.Corr.PairsN != 1 {
		t.Fatalf("corr rho/pairs 异常: rho=%v pairs=%d", c.Corr.MaxAbsRho, c.Corr.PairsN)
	}
	if c.Cost.CostUSD != 30 {
		t.Fatalf("cost delta=%v want 30", c.Cost.CostUSD)
	}
}

func TestAssembleSingleMissing(t *testing.T) {
	in := fullIn()
	in.NetState = "error"
	in.CapUSD = math.NaN()
	in.LiqMethod = ""
	c := Assemble(in)
	if c.Net.Quality != QInsufficient {
		t.Fatalf("net=%s want insufficient", c.Net.Quality)
	}
	if c.Cap.Quality != QInsufficient {
		t.Fatalf("cap=%s want insufficient", c.Cap.Quality)
	}
	if c.Liq.Quality != QInsufficient {
		t.Fatalf("liq=%s want insufficient", c.Liq.Quality)
	}
	if c.Risk.Quality != QOK || c.Cost.Quality != QOK {
		t.Fatal("无关维不应受影响")
	}
}

func TestAssembleAllMissing(t *testing.T) {
	in := In{Key: "x", Act: 1}
	c := Assemble(in)
	for _, q := range []string{c.Net.Quality, c.Risk.Quality, c.Cap.Quality,
		c.Corr.Quality, c.Liq.Quality, c.Cost.Quality} {
		if q != QInsufficient && q != QUnknown {
			t.Fatalf("全缺维 quality=%s 非 insufficient/unknown", q)
		}
	}
	// 全缺不虚构：数值须 NaN/零
	if !math.IsNaN(c.Cost.GrossUSD) || !math.IsNaN(c.Cap.USD) {
		t.Fatal("缺数据不得填 0/伪值")
	}
}

func TestCapacityPaperUnknownNoFabrication(t *testing.T) {
	in := fullIn()
	in.Act = 1
	in.CapPaperOnly = true
	c := Assemble(in)
	if c.Cap.Quality != QUnknown || c.Cap.Method != "paper_exempt" {
		t.Fatalf("paper cap quality=%s method=%s want unknown/paper_exempt",
			c.Cap.Quality, c.Cap.Method)
	}
	// unknown 不带估算值——USD 保留传入值仅作参考不作读数
	if c.Cap.Quality == QOK {
		t.Fatal("paper 期容量禁出 ok")
	}
}

func TestRiskNoRUnitUnknown(t *testing.T) {
	in := fullIn()
	in.RUnitUSD, in.UnitNotionalUSD, in.ResolveSrc = 0, 0, "no_runit"
	in.RiskState = "na" // bot/earn 无 R_unit 估算器族类
	c := Assemble(in)
	if c.Risk.Quality != QUnknown {
		t.Fatalf("risk=%s want unknown", c.Risk.Quality)
	}
	// strat 缺种子键=no_runit 无 na→insufficient（数据缺非估算器缺）
	in2 := fullIn()
	in2.RUnitUSD, in2.ResolveSrc = 0, "no_runit"
	if q := Assemble(in2).Risk.Quality; q != QInsufficient {
		t.Fatalf("strat no_runit=%s want insufficient", q)
	}
}

func TestCorrStates(t *testing.T) {
	// na→unknown（strat/earn 无独立组件）
	in := fullIn()
	in.CorrState = "na"
	if q := Assemble(in).Corr.Quality; q != QUnknown {
		t.Fatalf("corr na=%s want unknown", q)
	}
	// 有成员无足对→insufficient
	in2 := fullIn()
	in2.CorrAll = map[string]map[string]float64{
		"bot:1": dateHPR(3, 0.01), "cmc:9": dateHPR(3, -0.005),
	}
	c2 := Assemble(in2)
	if c2.Corr.Quality != QInsufficient || c2.Corr.PairsN != 0 {
		t.Fatalf("corr thin=%s pairs=%d want insufficient/0", c2.Corr.Quality, c2.Corr.PairsN)
	}
	// self 排除——全同成员不计对
	in3 := fullIn()
	in3.CorrSelf = []string{"bot:1", "bot:2"}
	in3.CorrAll["bot:2"] = dateHPR(15, 0.02)
	c3 := Assemble(in3)
	if c3.Corr.PairsN != 2 { // bot1×cmc + bot2×cmc（self 互不计）
		t.Fatalf("self-excl pairs=%d want 2", c3.Corr.PairsN)
	}
}

func TestStaleState(t *testing.T) {
	in := fullIn()
	in.NetState = "stale"
	in.CapState = "stale"
	c := Assemble(in)
	if c.Net.Quality != QStale || c.Cap.Quality != QStale {
		t.Fatalf("stale net=%s cap=%s want stale", c.Net.Quality, c.Cap.Quality)
	}
}

// TestNetDenomGate O-60470 分母闸矩阵——unit 非空（有样本）→
// denom_usd>0 方可 q=ok；0/NaN/负→NaN+insufficient 禁 0 冒充。
func TestNetDenomGate(t *testing.T) {
	// 三 unit 各有真分母→ok（ret_day=在册资本/R=1R/usd_day=恒等1）
	for _, tc := range []struct {
		unit  string
		denom float64
	}{
		{"ret_day", 100}, {"R", 150}, {"usd_day", 1},
	} {
		in := fullIn()
		in.NetUnit, in.NetDenom = tc.unit, tc.denom
		c := Assemble(in)
		if c.Net.Quality != QOK || c.Net.DenomUSD != tc.denom {
			t.Fatalf("unit=%s denom=%v → q=%s d=%v want ok/%v",
				tc.unit, tc.denom, c.Net.Quality, c.Net.DenomUSD, tc.denom)
		}
	}
	// 缺分母三面（0 冒充病灶/NaN/负）→NaN+insufficient
	for _, d := range []float64{0, math.NaN(), -50} {
		in := fullIn()
		in.NetUnit, in.NetDenom = "ret_day", d
		c := Assemble(in)
		if c.Net.Quality != QInsufficient {
			t.Fatalf("denom=%v → q=%s want insufficient", d, c.Net.Quality)
		}
		if !math.IsNaN(c.Net.DenomUSD) {
			t.Fatalf("denom=%v 须归一 NaN 不得出件 %v", d, c.Net.DenomUSD)
		}
	}
	// R 未解（no_runit→NaN）→insufficient 不虚构
	in := fullIn()
	in.NetUnit, in.NetDenom = "R", math.NaN()
	if c := Assemble(in); c.Net.Quality != QInsufficient {
		t.Fatalf("R no_runit q=%s want insufficient", c.Net.Quality)
	}
	// 无样本 missing 行 denom=0 不升级 ok（N=0 闸先咬）
	in = fullIn()
	in.NetN, in.NetDenom, in.NetState = 0, 0, "missing"
	if c := Assemble(in); c.Net.Quality != QInsufficient || !math.IsNaN(c.Net.DenomUSD) {
		t.Fatalf("missing 行 q=%s d=%v want insufficient/NaN", c.Net.Quality, c.Net.DenomUSD)
	}
}

func TestCostGrossNaN(t *testing.T) {
	in := fullIn()
	in.CostGross = math.NaN()
	c := Assemble(in)
	if c.Cost.Quality != QOK {
		t.Fatalf("cost quality=%s want ok（gross 缺不污 net）", c.Cost.Quality)
	}
	if !math.IsNaN(c.Cost.CostUSD) {
		t.Fatal("gross NaN→cost delta 须 NaN 不虚构")
	}
}
