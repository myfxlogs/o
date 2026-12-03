// riskaudit_test.go —— O-54618 风险审计装配矩阵纯测（零库零桩——
// GetF 假值注入全谱判态）。
package riskaudit

import (
	"fmt"
	"math"
	"testing"
)

func fakeGetF(m map[string]float64) func(string) (float64, error) {
	return func(k string) (float64, error) {
		if v, ok := m[k]; ok {
			return v, nil
		}
		return 0, fmt.Errorf("missing")
	}
}

func hasQ(qs []string, want string) bool {
	for _, q := range qs {
		if q == want {
			return true
		}
	}
	return false
}

func closeE(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// dir 仓全键在案——unit_n/max_loss/implied_f/n_cap 算术可复查链
// （$50 名义/单位名义 $10000/stop 0.15+fric 0.002→R_unit=1520;
// NAV=120000/f_active=0.1→n_cap=floor(12000/1520)=7）。
func TestFinalizeDirFull(t *testing.T) {
	a := Finalize(RawAtom{Key: "pos#1", Kind: "position", Fam: "dir_perp_mom",
		Inst: "BTC-USDT-SWAP", Dir: "short_perp", Gross: 50, Net: -50,
		Margin: 50, MarginQ: QMarginProxy, Stop: 0.15, Fric: 0.002},
		120000, true, fakeGetF(map[string]float64{
			"riskunit.fam.dir_perp_mom.unit_notional_usd": 10000,
			"riskunit.fam.dir_perp_mom.f_active":          0.1,
		}))
	if !closeE(a.RUnit, 1520) || !closeE(a.UnitN, 0.005) ||
		!closeE(a.MaxLoss, 7.6) || !closeE(a.ImpliedF, 7.6/120000) {
		t.Fatalf("算术链错: %+v", a)
	}
	if !closeE(a.UNot, 10000) { // 解析后单位名义写回——API 可复查禁假 0
		t.Fatalf("UNot 写回错: %+v", a)
	}
	if !closeE(a.NCap, 7) || !closeE(a.FActive, 0.1) || a.CapState != CapUnder {
		t.Fatalf("帽上下文错: %+v", a)
	}
	if hasQ(a.Quality, QNoRUnit) || hasQ(a.Quality, QNoFActive) ||
		!hasQ(a.Quality, QMarginProxy) {
		t.Fatalf("质量标错: %v", a.Quality)
	}
}

// 键全缺——no_runit+no_f_active+margin 缺如实标（禁 0 冒充未知）；
// u_not 缺但 r_unit 在→按 1R 计+no_unit_notional 标。
func TestFinalizeMissingKeys(t *testing.T) {
	a := Finalize(RawAtom{Key: "pos#9", Kind: "position", Fam: "unseeded_fam",
		Inst: "X", Dir: "long_perp", Gross: 100, Net: 100,
		MarginQ: QMarginProxy, Margin: 100, Stop: 0.15, Fric: 0.002},
		120000, true, fakeGetF(nil))
	if !hasQ(a.Quality, QNoRUnit) || !hasQ(a.Quality, QNoFActive) ||
		a.Missing() != true {
		t.Fatalf("缺键标错: %+v", a)
	}
	if !math.IsNaN(a.MaxLoss) || !math.IsNaN(a.UnitN) || !math.IsNaN(a.UNot) ||
		!math.IsNaN(a.RUnit) { // 缺键 rUnit=0 禁写回——optional 缺席非假 0
		t.Fatalf("不可测应 NaN: %+v", a)
	}
	// r_unit 有但 unit_notional 缺→按 1R 保守计。
	b := Finalize(RawAtom{Key: "pos#10", Kind: "position", Fam: "f2",
		Inst: "Y", Dir: "long_perp", Gross: 300, Net: 300,
		MarginQ: QMarginExact, Margin: 300},
		120000, true, fakeGetF(map[string]float64{
			"riskunit.fam.f2.r_unit_usd": 150,
			"riskunit.fam.f2.f_active":   0.2,
		}))
	if !closeE(b.UnitN, 2) || !closeE(b.MaxLoss, 300) ||
		!closeE(b.UNot, 150) || !hasQ(b.Quality, QNoUNot) {
		t.Fatalf("1R 兜底错: %+v", b)
	}
}

// NAV 缺——nav_missing_or_stale 标+implied_f/n_cap 不可测（禁 0 冒充）。
func TestFinalizeNavMissing(t *testing.T) {
	a := Finalize(RawAtom{Key: "pos#2", Kind: "position", Fam: "dir_perp_mom",
		Inst: "BTC", Dir: "long_perp", Gross: 50, Net: 50,
		MarginQ: QMarginExact, Margin: 50, Stop: 0.15, Fric: 0.002},
		0, false, fakeGetF(map[string]float64{
			"riskunit.fam.dir_perp_mom.unit_notional_usd": 10000,
			"riskunit.fam.dir_perp_mom.f_active":          0.1,
		}))
	if !hasQ(a.Quality, QNavMissing) || !math.IsNaN(a.ImpliedF) ||
		!math.IsNaN(a.NCap) {
		t.Fatalf("NAV 缺面错: %+v", a)
	}
	if math.IsNaN(a.UnitN) || math.IsNaN(a.MaxLoss) {
		t.Fatalf("NAV 缺不该拦单位数/最大亏——原子级量可算: %+v", a)
	}
}

// 网格钦定层名义——UNot 盖键源+r_unit 等比缩放+grid_upper_bound;
// UnitEst=unit_estimated 标。
func TestFinalizeGridUNot(t *testing.T) {
	getF := fakeGetF(map[string]float64{
		"riskunit.fam.grid_spot.r_unit_usd":        500,
		"riskunit.fam.grid_spot.unit_notional_usd": 500,
	})
	a := Finalize(RawAtom{Key: "bot#3", Kind: "bot", Fam: "grid_spot",
		Venue: "okx", Inst: "BTC-USDT", Gross: 10000, Net: math.NaN(),
		MarginQ: QMarginNA, UNot: 200}, // 层名义 200 盖种子 500
		120000, true, getF)
	if !closeE(a.RUnit, 200) || !closeE(a.UnitN, 50) || !closeE(a.UNot, 200) ||
		!hasQ(a.Quality, QGridUpperBound) || !hasQ(a.Quality, QDirUnmeasured) {
		t.Fatalf("网格缩放错: %+v", a)
	}
	b := Finalize(RawAtom{Key: "bot#4", Kind: "bot", Fam: "grid_spot",
		Venue: "okx", Inst: "BTC-USDT", Gross: 10000, Net: math.NaN(),
		MarginQ: QMarginNA, UNot: 1000, UnitEst: true},
		120000, true, getF)
	if !hasQ(b.Quality, QUnitEstimated) {
		t.Fatalf("unit_estimated 缺标: %+v", b)
	}
}

// DCD premium 口径——UnitIsR:u_not=R_unit 自身；exempt 原子=不适用。
func TestFinalizeDCDAndExempt(t *testing.T) {
	a := Finalize(RawAtom{Key: "pos#5", Kind: "position", Fam: "dcd_put",
		Venue: "deribit", Inst: "BTC-PUT", Dir: "dcd_put", Gross: 100, Net: 100,
		MarginQ: QMarginNA, UnitIsR: true},
		120000, true, fakeGetF(map[string]float64{
			"riskunit.fam.dcd_put.r_unit_usd": 50,
		}))
	if !closeE(a.UnitN, 2) || !closeE(a.MaxLoss, 100) || !closeE(a.UNot, 50) {
		t.Fatalf("DCD premium 口径错: %+v", a)
	}
	e := Finalize(RawAtom{Key: "trx#liquid", Kind: "trx_liquid", Venue: "tron",
		Coin: "TRX", Gross: 42000, Net: 42000, MarginQ: QMarginNA, Exempt: true},
		120000, true, fakeGetF(nil))
	if !hasQ(e.Quality, QNA) || e.Missing() {
		t.Fatalf("豁免原子不应计缺输入: %+v", e)
	}
	if !math.IsNaN(e.UNot) { // 豁免原子单位名义不适用——optional 缺席禁假 0
		t.Fatalf("豁免 UNot 应 NaN: %+v", e)
	}
}

// 族聚合——帽=族级约束（util=unit_n_total/n_cap）;over/near/under 判态。
func TestFamiliesCapState(t *testing.T) {
	getF := fakeGetF(map[string]float64{
		"riskunit.fam.dir_perp_mom.unit_notional_usd": 10000,
		"riskunit.fam.dir_perp_mom.f_active":          0.005, // n_cap=floor(600/1520)=0
		"riskunit.fam.grid_spot.r_unit_usd":           200,
		"riskunit.fam.grid_spot.unit_notional_usd":    200,
		"riskunit.fam.grid_spot.f_active":             0.05, // n_cap=floor(6000/200)=30
	})
	atoms := []Atom{
		Finalize(RawAtom{Key: "p1", Kind: "position", Fam: "dir_perp_mom",
			Inst: "BTC", Dir: "long_perp", Gross: 50000, Net: 50000,
			MarginQ: QMarginProxy, Margin: 50000, Stop: 0.15, Fric: 0.002},
			120000, true, getF),
		Finalize(RawAtom{Key: "b1", Kind: "bot", Fam: "grid_spot",
			Inst: "BTC-USDT", Gross: 9000, Net: math.NaN(),
			MarginQ: QMarginNA, UNot: 300},
			120000, true, getF),
	}
	fams := Families(atoms, 120000, true, getF, 0.8, 0.15, 0.002)
	if len(fams) != 2 {
		t.Fatalf("族数=%d", len(fams))
	}
	byFam := map[string]Family{}
	for _, f := range fams {
		byFam[f.Fam] = f
	}
	g := byFam["grid_spot"]
	if !closeE(g.UnitN, 30) || !closeE(g.NCap, 30) || g.CapState != CapOver {
		t.Fatalf("网格族帽态错: %+v", g)
	}
	d := byFam["dir_perp_mom"]
	if !closeE(d.UnitN, 5) || !closeE(d.NCap, 0) || d.CapState != CapNo {
		t.Fatalf("dir 族 n_cap=0 应 no_cap 非 over: %+v", d)
	}
	if math.IsNaN(d.ImpliedF) || !closeE(d.ImpliedF, 7600.0/120000) {
		t.Fatalf("族 implied_f 错: %+v", d)
	}
}

// 族帽态欠判纪律——缺输入在案时 under 降级 partial_cap（不给安全错觉）；
// over/near 告警侧仍如实断言；全不可测=totals NaN 非假 0。
func TestFamiliesPartialCap(t *testing.T) {
	getF := fakeGetF(map[string]float64{
		"riskunit.fam.grid_spot.r_unit_usd":        200,
		"riskunit.fam.grid_spot.unit_notional_usd": 200,
		"riskunit.fam.grid_spot.f_active":          0.05, // n_cap=floor(6000/200)=30
	})
	mk := func(key string, gross float64, mq string) Atom {
		return Finalize(RawAtom{Key: key, Kind: "bot", Fam: "grid_spot",
			Inst: "X", Gross: gross, Net: gross, MarginQ: mq},
			120000, true, getF)
	}
	// 部分实测 under（缺输入原子在案）→partial_cap。
	f := Families([]Atom{mk("b1", 2000, QMarginExact), mk("b2", 200, "")},
		120000, true, getF, 0.8, 0, 0)[0]
	if f.CapState != CapPartial || !closeE(f.UnitN, 11) || f.Missing != 1 {
		t.Fatalf("部分实测欠判错: %+v", f)
	}
	// 全不可测（缺输入在案）→totals=NaN 非假 0+partial_cap。
	f = Families([]Atom{mk("b3", 0, ""), mk("b4", 0, QMarginNA)},
		120000, true, getF, 0.8, 0, 0)[0]
	if !math.IsNaN(f.UnitN) || !math.IsNaN(f.MaxLoss) {
		t.Fatalf("全不可测 totals 应 NaN: %+v", f)
	}
	if f.CapState != CapPartial || f.Missing != 1 {
		t.Fatalf("全不可测帽态应 partial_cap: %+v", f)
	}
	// 零已测+零缺输入=真空仓——帽内如实（无错觉可藏）。
	f = Families([]Atom{mk("b5", 0, QMarginExact)}, 120000, true, getF, 0.8, 0, 0)[0]
	if f.CapState != CapUnder || f.Missing != 0 {
		t.Fatalf("真空仓帽态应 under_cap: %+v", f)
	}
	// over/near 告警侧——缺输入不降级（已测和已越线是真警报）。
	f = Families([]Atom{mk("b6", 6200, QMarginExact), mk("b7", 0, "")},
		120000, true, getF, 0.8, 0, 0)[0]
	if f.CapState != CapOver {
		t.Fatalf("缺输入不掩 over: %+v", f)
	}
}

// 无族原子不入聚合（帽=族级约束——无族无帽语义同源）。
func TestFamiliesNoFam(t *testing.T) {
	atoms := []Atom{Finalize(RawAtom{Key: "c1", Kind: "cmc_pos",
		Venue: "cmc", Inst: "XAUUSD", Gross: 10758, Net: -10758,
		MarginQ: QMarginExact, Margin: 2151},
		120000, true, fakeGetF(nil))}
	if len(Families(atoms, 120000, true, fakeGetF(nil), 0.8, 0, 0)) != 0 {
		t.Fatal("无族原子不应入族聚合")
	}
}
