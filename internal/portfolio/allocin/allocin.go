// Package allocin —— allocator 引擎输入卡纯函数包（工单O-54616 波次二
// D1 canonical 执行面）。每族一拍一卡：六维（净收益/单位风险/容量/
// 相关性/流动性/成本）×每维 src+quality 四态机读。
//
// 硬边界（spec 禁线）：
//   - 纯度量——卡只产读数，零闸接零决策（消费归 D2 shadow allocator）。
//   - 缺口如实标不虚构：quality 四态 ok/unknown/insufficient/stale，
//     数值缺席=NaN 不填 0；估算式未进 canonical 前禁出现在卡里。
//   - 全部判据/方法名/口径=canonical docs/designs/allocator-inputs.md
//     钦定——本包零第二口径。
//   - 族枚举/NAV/相关性序列不在本包——cmd/core 层复用 evlSubjects/
//     rcpNAV/rcpSeries 同源（spec：禁第二套枚举禁 NAV 面重造）。
package allocin

import (
	"math"
	"sort"

	"o/internal/platform/evstat"
)

// Quality 四态机读——每维必填其一：
//
//	ok=源在案新鲜口径已应用；unknown=该族类无此维估算器（钦定豁免
//	  如 paper 期容量）；insufficient=源在但样本/读数不足；
//	stale=源在但超鲜度窗（剔除出读数如实标）。
const (
	QOK           = "ok"
	QUnknown      = "unknown"
	QInsufficient = "insufficient"
	QStale        = "stale"
)

// DimMeta 每维公共头——Src=数据源机读词，Quality=四态。
type DimMeta struct {
	Src     string
	Quality string
}

// NetDim 净收益维——ladder 原生均值直引（strat=R/笔、bot=ret_day、
// earn=USD/日），DenomUSD=族资本分母（逐 unit 口径见 canonical
// 分母口径表；mean×denom=USD 可比边际收益。NaN=无真实分母）。
type NetDim struct {
	DimMeta
	Mean     float64 // ladder 原生均值
	Unit     string  // "R"|"ret_day"|"usd_day" 机读口径
	N        int     // 样本数（窗内有效日/笔）
	DenomUSD float64 // 族资本分母 USD（NaN=不可比——禁 0 冒充）
}

// RiskDim 单位风险维——riskcap.ResolveRUnit 直引（r_unit=单位最大
// 可信亏损 USD；ResolveSrc 记解析径 fam_key/dir_stop+fric/inst_key/
// no_runit）。
type RiskDim struct {
	DimMeta
	RUnitUSD        float64
	UnitNotionalUSD float64
	ResolveSrc      string
}

// CapDim 容量维——族可装本金上限 USD（NaN=不可估）。Method 机读：
// vol_participation=参与率×24h量估算（canonical 钦定式）；
// paper_exempt=paper 期钦定 unknown；no_inst=无标的可估。
type CapDim struct {
	DimMeta
	USD       float64
	Method    string
	Vol24hUSD float64 // 参考读数（参与率分母原料）
}

// CorrDim 相关性维——成员组件 vs 全组件两两 Pearson 取 max|rho|
// （HPR 日序列同源 portcap；MinObs 不足对不计）。Cluster=簇标签
// （bot 族=成员共簇；strat/earn 无独立组件=unknown 不虚构）。
type CorrDim struct {
	DimMeta
	Cluster   string
	MaxAbsRho float64 // NaN=无足样本对
	PairsN    int     // 足样本对数（N>=MinObs）
	MemberN   int     // 族成员组件数
}

// LiqDim 流动性维——退出时间+成本双读数。Method 机读：
// const_exit=钦定常量类（strat/earn）；grid_span=网格跨度÷日波幅
// 估算式（canonical 钦定）。
type LiqDim struct {
	DimMeta
	ExitDays    float64
	ExitCostBps float64
	Method      string
}

// CostDim 成本维——毛/净双值（net 已含成本——ladder net 口径；
// gross=毛值 NaN=不可拆如实标）。Unit="usd"|"native" 记口径。
type CostDim struct {
	DimMeta
	NetUSD     float64 // 窗内净额
	GrossUSD   float64 // NaN=毛值不可拆
	CostUSD    float64 // 毛−净（NaN=不可算）
	Unit       string  // "usd"|"native"
	WindowDays int
}

// Card 引擎输入卡——一族一卡六维全字段。
type Card struct {
	Key  string
	Act  int // 实然档序数（evlSubj.act 同口径）
	Net  NetDim
	Risk RiskDim
	Cap  CapDim
	Corr CorrDim
	Liq  LiqDim
	Cost CostDim
}

// In 装配原料——cmd/core 读面把各源读数+成败态喂入，本包只做
// quality 判定与字段归一（纯函数——矩阵单测全覆盖）。
type In struct {
	Key string
	Act int

	NetMean  float64
	NetUnit  string
	NetN     int
	NetDenom float64 // 族资本分母 USD——<=0/NaN=无真实分母（禁 0 冒充）
	NetState string  // ""=ok | "missing"=无样本 | "error"=读败

	RUnitUSD        float64
	UnitNotionalUSD float64
	ResolveSrc      string // ""=未评估
	RiskState       string

	CapUSD       float64 // NaN=不可估
	CapVol24h    float64
	CapMethod    string // ""=未评估 | "vol_participation"|"no_inst"
	CapPaperOnly bool   // paper 期→钦定 unknown
	CapState     string

	CorrCluster string
	CorrSelf    []string                      // 族成员组件键
	CorrAll     map[string]map[string]float64 // 全组件 date→hpr
	CorrMinObs  int
	CorrState   string // ""=可评 | "na"=族类无独立组件（strat/earn）

	LiqExitDays    float64
	LiqExitCostBps float64
	LiqMethod      string // ""=未评估
	LiqState       string

	CostNet    float64
	CostGross  float64 // NaN=不可拆
	CostUnit   string
	CostWindow int
	CostState  string
}

// Assemble 六维装配——quality 判定矩阵（canonical 逐条钦定）：
//
//	net N>0∧denom>0→ok（分母缺/非正→insufficient，禁 0 冒充）；
//	risk rUnit>0→ok，state=na→unknown；cap paper→unknown，未评
//	估→insufficient；corr na→unknown，无足对→insufficient；
//	liq/cost method/窗空→insufficient，余→ok。
func Assemble(in In) Card {
	c := Card{Key: in.Key, Act: in.Act}

	c.Net = NetDim{Mean: in.NetMean, Unit: in.NetUnit, N: in.NetN,
		DenomUSD: in.NetDenom, DimMeta: dimMeta("evladder", in.NetState, in.NetN > 0)}
	if !(in.NetDenom > 0) {
		c.Net.DenomUSD = math.NaN() // 缺/0/负→NaN（0=伪真值冒充永禁）
	}
	if c.Net.Quality == QOK && math.IsNaN(c.Net.DenomUSD) {
		c.Net.Quality = QInsufficient // 有样本无真实分母=不可比（D2 刚需）
	}

	c.Risk = RiskDim{RUnitUSD: in.RUnitUSD, UnitNotionalUSD: in.UnitNotionalUSD,
		ResolveSrc: in.ResolveSrc, DimMeta: dimMeta("riskunit", in.RiskState, in.RUnitUSD > 0)}

	// 未评估维数值归一 NaN——0 会被误读为「零容量/零净额」实值，
	// 缺席必须显式 NaN（spec：缺口如实标不虚构）。
	capUSD := in.CapUSD
	if in.CapMethod == "" {
		capUSD = math.NaN()
	}
	c.Cap = CapDim{USD: capUSD, Method: in.CapMethod, Vol24hUSD: in.CapVol24h,
		DimMeta: dimMeta("md_ticks", in.CapState, !in.CapPaperOnly && in.CapMethod != "")}
	switch {
	case in.CapPaperOnly:
		c.Cap.Quality, c.Cap.Method = QUnknown, "paper_exempt"
	case in.CapState == "" && in.CapMethod == "":
		c.Cap.Quality = QInsufficient // 评估未跑（非源败非豁免）
	case c.Cap.Quality == QOK && (math.IsNaN(in.CapUSD) || in.CapUSD <= 0):
		c.Cap.Quality = QInsufficient // 估算产出非正值不虚构
	}

	c.Corr = corrDim(in)

	liqDays, liqBps := in.LiqExitDays, in.LiqExitCostBps
	if in.LiqMethod == "" {
		liqDays, liqBps = math.NaN(), math.NaN()
	}
	c.Liq = LiqDim{ExitDays: liqDays, ExitCostBps: liqBps,
		Method: in.LiqMethod, DimMeta: dimMeta("allocin.liq", in.LiqState, in.LiqMethod != "")}

	costNet, costGross := in.CostNet, in.CostGross
	if in.CostWindow <= 0 {
		costNet, costGross = math.NaN(), math.NaN() // 窗未装配→缺席 NaN 不填 0
	}
	c.Cost = CostDim{NetUSD: costNet, GrossUSD: costGross,
		CostUSD: costDelta(costGross, costNet), Unit: in.CostUnit,
		WindowDays: in.CostWindow, DimMeta: dimMeta("evladder+fin_paper_fill",
			in.CostState, in.CostWindow > 0 && !math.IsNaN(in.CostNet))}
	return c
}

// dimMeta quality 初判——state 显式态优先（error/missing→
// insufficient、stale→stale、na→unknown 族类无估算器钦定）；
// hasData=false→insufficient；余→ok。
func dimMeta(src, state string, hasData bool) DimMeta {
	switch state {
	case "stale":
		return DimMeta{Src: src, Quality: QStale}
	case "error", "missing":
		return DimMeta{Src: src, Quality: QInsufficient}
	case "na":
		return DimMeta{Src: src, Quality: QUnknown}
	}
	if !hasData {
		return DimMeta{Src: src, Quality: QInsufficient}
	}
	return DimMeta{Src: src, Quality: QOK}
}

// corrDim 相关性维装配——member×(all−self) 两两 Pearson，
// 交集日>=MinObs 计足样本对；MaxAbsRho 取 |rho| 最大（保守向
// 高相关读数——skill「拿不准往高调」）。state=na→unknown。
func corrDim(in In) CorrDim {
	d := CorrDim{Cluster: in.CorrCluster, MemberN: len(in.CorrSelf),
		MaxAbsRho: math.NaN(), DimMeta: DimMeta{Src: "portcap_hpr", Quality: QInsufficient}}
	if in.CorrState == "na" {
		d.Quality = QUnknown
		d.Src = "na"
		return d
	}
	self := map[string]bool{}
	for _, m := range in.CorrSelf {
		self[m] = true
	}
	maxRho := 0.0
	for _, m := range in.CorrSelf {
		for k, other := range in.CorrAll {
			if self[k] {
				continue
			}
			xs, ys := alignDates(in.CorrAll[m], other)
			if len(xs) < in.CorrMinObs {
				continue
			}
			r := math.Abs(evstat.Pearson(xs, ys))
			d.PairsN++
			if r > maxRho {
				maxRho = r
			}
		}
	}
	if d.PairsN > 0 {
		d.MaxAbsRho = maxRho
		d.Quality = QOK
	} else if len(in.CorrSelf) > 0 {
		d.Quality = QInsufficient // 有成员但全对样本不足
	} else {
		d.Quality = QInsufficient
	}
	return d
}

// alignDates 两 HPR 序列日期交集对齐（同日配对——缺日不虚构，
// portcap.alignHPR 同口径）。
func alignDates(a, b map[string]float64) ([]float64, []float64) {
	keys := make([]string, 0, len(a))
	for d := range a {
		if vb, ok := b[d]; ok && !math.IsNaN(a[d]) && !math.IsNaN(vb) {
			keys = append(keys, d)
		}
	}
	sort.Strings(keys)
	xs := make([]float64, 0, len(keys))
	ys := make([]float64, 0, len(keys))
	for _, d := range keys {
		xs = append(xs, a[d])
		ys = append(ys, b[d])
	}
	return xs, ys
}

// costDelta 毛−净——任一 NaN→NaN 不虚构。
func costDelta(gross, net float64) float64 {
	if math.IsNaN(gross) || math.IsNaN(net) {
		return math.NaN()
	}
	return gross - net
}
