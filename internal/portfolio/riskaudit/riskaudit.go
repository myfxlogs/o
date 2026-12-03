// Package riskaudit —— 仓位风险审计原子装配纯函数层（工单O-54618 B4）。
// 单源纪律：r_unit/unit_notional 解析=riskcap.ResolveRUnit（B1/B2
// 单源）；n_cap=floor(NAV×f/r_unit)=riskunit.Units（Vince 3.34）；
// implied_f=riskunit.FImplicit 同构。本包零 IO——NAV/config 全注入。
// 硬规则：未知/不可测=NaN+质量标显式落位，禁 0 冒充未知。
package riskaudit

import (
	"math"
	"time"

	"o/internal/portfolio/riskcap"
	"o/internal/portfolio/riskunit"
)

// 质量词表（canonical docs/designs/position-risk-audit.md §四——
// 机读 flag；margin_*/not_applicable/grid_upper_bound/stale_source=
// 信息级；no_*/unit_estimated/direction_unmeasured/insufficient_input=
// 缺输入级，summary.missing 计数位）。
const (
	QOK             = "ok"
	QNoRUnit        = "no_runit"
	QNoUNot         = "no_unit_notional"
	QNoFActive      = "no_f_active"
	QNavMissing     = "nav_missing_or_stale"
	QMarginExact    = "margin_exact"
	QMarginProxy    = "margin_proxy"
	QMarginMissing  = "margin_missing"
	QMarginNA       = "margin_not_applicable"
	QDirUnmeasured  = "direction_unmeasured"
	QUnitEstimated  = "unit_estimated"
	QGridUpperBound = "grid_upper_bound"
	QStale          = "stale_source"
	QNA             = "not_applicable"
	QInsuffInput    = "insufficient_input"
)

// 帽态词表（fam 级——判态全后端算定，前端零判据）。
const (
	CapNo      = "no_cap"
	CapUnder   = "under_cap"
	CapNear    = "near_cap"
	CapOver    = "over_cap"
	CapPartial = "partial_cap" // 部分可测欠判——缺输入原子在案时 under 不给安全错觉
)

// RawAtom 装配层原料——DB 读段（cmd/core/riskaudit_book.go）供给；
// 风险计算由 Finalize 一件落位。
type RawAtom struct {
	Key, Kind, RefID, Fam, Venue, Inst, Coin, Dir, State string
	Gross, Net, Locked                                   float64 // NaN=不可测
	Stale                                                bool
	Asof                                                 time.Time
	Margin                                               float64
	MarginQ                                              string // margin_exact/proxy/missing/not_applicable(装配层判源)
	Cluster                                              string
	UNot                                                 float64 // 调用方钦定单位名义(grid=层名义);0=走解析值
	UnitEst                                              bool    // UNot 为估算来源(investment/gridNum)
	UnitIsR                                              bool    // DCD premium 口径:单位名义=R_unit 自身
	Exempt                                               bool    // TRX/Earn/停泊:风险单位不适用
	Stop, Fric                                           float64 // dir 运行时算入参(shadow/sizing 同径)
}

// Atom 审计原子——Finalize 产出（NaN=不可测,禁 0 冒充）。
type Atom struct {
	RawAtom
	UnitN, RUnit, MaxLoss, ImpliedF float64
	FActive, NCap, CapUtil          float64
	CapState                        string
	Quality                         []string
}

// Missing 缺输入判定——缺输入级质量标任一在列=真（summary.missing
// 计数口径单源，勿在别处再判）。
func (a Atom) Missing() bool {
	for _, q := range a.Quality {
		switch q {
		case QNoRUnit, QNoUNot, QNoFActive, QNavMissing, QMarginMissing,
			QDirUnmeasured, QUnitEstimated, QInsuffInput:
			return true
		}
	}
	return false
}

// Finalize 原子级风险换算——R_unit 解析/单位数/最大可信亏损/隐含 f/
// 帽上下文/质量标一件落位。
func Finalize(a RawAtom, nav float64, navOK bool, getF riskcap.GetF) Atom {
	out := Atom{RawAtom: a, UnitN: math.NaN(), RUnit: math.NaN(),
		MaxLoss: math.NaN(), ImpliedF: math.NaN(), FActive: math.NaN(),
		NCap: math.NaN(), CapUtil: math.NaN(), CapState: CapNo}
	out.UNot = math.NaN() // UNot 载解析后有效值；不可测=NaN→optional 缺席禁 0 冒充
	q := []string{}
	if a.Stale {
		q = append(q, QStale)
	}
	if a.MarginQ != "" {
		q = append(q, a.MarginQ)
	} else {
		q = append(q, QMarginMissing)
	}
	if !navOK || nav <= 0 || math.IsNaN(nav) {
		q = append(q, QNavMissing)
	}
	if a.Exempt { // TRX/Earn/停泊面——风险单位不适用不硬造
		out.Quality = append(q, QNA)
		return out
	}
	rUnit, uNot, _ := riskcap.ResolveRUnit(getF, a.Fam, a.Inst, a.Stop, a.Fric)
	if a.UNot > 0 {
		if rUnit > 0 && uNot > 0 && !a.UnitIsR {
			rUnit *= a.UNot / uNot // 族种子等比缩放（全穿损失带宽同比例放大）
			if a.Kind == "bot" {
				q = append(q, QGridUpperBound)
			}
		}
		uNot = a.UNot
	}
	if a.UnitEst {
		q = append(q, QUnitEstimated)
	}
	if a.UnitIsR {
		uNot = rUnit // DCD premium 口径:1 单位名义=R_unit 自身
	}
	if rUnit > 0 {
		out.RUnit = rUnit // 可解才写回——缺键 0 禁伪成真值（optional 缺席）
	} else {
		q = append(q, QNoRUnit)
	}
	if uNot <= 0 && rUnit > 0 {
		uNot, q = rUnit, append(q, QNoUNot) // 单位名义缺→按 1R 保守计并标注
	}
	if uNot > 0 {
		out.UNot = uNot // 解析/缩放后单位名义写回——API 可复查真值
	}
	if uNot > 0 && a.Gross > 0 && !math.IsNaN(a.Gross) {
		out.UnitN = a.Gross / uNot
	}
	if out.UnitN > 0 && rUnit > 0 {
		out.MaxLoss = out.UnitN * rUnit
	}
	if navOK && nav > 0 && out.MaxLoss > 0 {
		out.ImpliedF = out.MaxLoss / nav
	}
	if math.IsNaN(a.Net) {
		q = append(q, QDirUnmeasured)
	}
	if a.Fam != "" {
		// f_active 键读=族上下文独立位（r_unit 缺不该连带遮 f 缺——
		// 两缺各标各的）；n_cap/cap_util 才须 rUnit+navOK 双原。
		if f, err := getF("riskunit.fam." + a.Fam + ".f_active"); err == nil && f > 0 {
			out.FActive = f
			if rUnit > 0 && navOK && nav > 0 {
				out.NCap = math.Floor(riskunit.Units(nav, f, rUnit))
				if out.NCap > 0 {
					out.CapUtil = out.UnitN / out.NCap
					// 原子级帽对照只分 under/over——near 是聚合带宽
					// 语义（nearCap=1 与 over 同阈，fam 行才走真近帽阈）。
					out.CapState = capStateOf(out.CapUtil, 1)
				}
			}
		} else {
			q = append(q, QNoFActive)
		}
	}
	if len(q) == 0 {
		q = []string{QOK}
	}
	out.Quality = q
	return out
}

// Family 族聚合行——帽=族级约束（unit_n_total 对 n_cap 的占用率
// 才是利用率真口径，单仓行只显示族上下文）。
type Family struct {
	Fam                      string
	Atoms, Missing           int
	UnitN, MaxLoss, ImpliedF float64
	FActive, NCap, CapUtil   float64
	CapState                 string
}

// Families 逐 fam 聚合——fam 空的原子不入族（帽是族级约束，无族无帽；
// 无族原子各自的 cap 质量标已如实落）。
func Families(atoms []Atom, nav float64, navOK bool, getF riskcap.GetF,
	nearCap, stop, fric float64) []Family {
	type acc struct {
		f *Family
	}
	m := map[string]*acc{}
	var order []string
	for _, a := range atoms {
		if a.Fam == "" {
			continue
		}
		x := m[a.Fam]
		if x == nil {
			m[a.Fam] = &acc{f: &Family{Fam: a.Fam, UnitN: math.NaN(),
				MaxLoss: math.NaN(), ImpliedF: math.NaN(), FActive: math.NaN(),
				NCap: math.NaN(), CapUtil: math.NaN(), CapState: CapNo}}
			x = m[a.Fam]
			order = append(order, a.Fam)
		}
		f := x.f
		f.Atoms++
		if a.Missing() {
			f.Missing++
		}
		if !math.IsNaN(a.UnitN) {
			if math.IsNaN(f.UnitN) {
				f.UnitN = 0
			}
			f.UnitN += a.UnitN
		}
		if !math.IsNaN(a.MaxLoss) {
			if math.IsNaN(f.MaxLoss) {
				f.MaxLoss = 0
			}
			f.MaxLoss += a.MaxLoss
		}
	}
	var out []Family
	for _, fam := range order {
		f := m[fam].f
		// n_cap 用族种子级 r_unit（ResolveRUnit fam 层同径——dir 族
		// 需 stop/fric 运行时入参，与原子级同一对值）。
		rUnit, _, _ := riskcap.ResolveRUnit(getF, fam, "", stop, fric)
		if rUnit > 0 && navOK && nav > 0 {
			if fv, err := getF("riskunit.fam." + fam + ".f_active"); err == nil && fv > 0 {
				f.FActive = fv
				f.NCap = math.Floor(riskunit.Units(nav, fv, rUnit))
				if f.NCap > 0 {
					if !math.IsNaN(f.UnitN) {
						f.CapUtil = f.UnitN / f.NCap
						f.CapState = capStateOf(f.CapUtil, nearCap)
					} else {
						f.CapState = CapUnder // 零已测+零缺输入=真空仓帽内
					}
					// over/near 是告警侧对已测和如实断言；under 只含已测
					// 原子——缺输入在案时降级 partial_cap 不给安全错觉。
					if f.Missing > 0 && f.CapState == CapUnder {
						f.CapState = CapPartial
					}
				}
			}
		}
		if navOK && nav > 0 && !math.IsNaN(f.MaxLoss) {
			f.ImpliedF = f.MaxLoss / nav
		}
		out = append(out, *f)
	}
	return out
}

// capStateOf 帽态判定——util≥1=over;≥nearCap=near;余=under。
func capStateOf(util, nearCap float64) string {
	switch {
	case util >= 1:
		return CapOver
	case util >= nearCap:
		return CapNear
	}
	return CapUnder
}
