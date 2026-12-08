// evladder —— 证据→规模阶梯纯函数包（工单O-54608 波次二 C1 canonical
// 执行面）。四维证据（统计/窗覆盖/时间/成本）→等级 L0-L4→规模档建议。
//
// 硬边界（spec 禁线+skill 硬停止）：
//   - 本包只产「证据字段+规模建议」——零闸接零执行，统计判据禁当自动
//     扳机；摘牌/停用归现有裁定链。
//   - 「1 单位未定义不套公式」——消费 B1 canonical（docs/designs/
//     riskunit-canonical.md，feat/54602-riskunit-shadow）：R_unit=单位
//     最大 plausible 亏损，n=f×E/R_unit；本包不重造 R_unit，只在档位
//     映射处引用其档界语义。
//   - 全阈值走 Thresh 配置键——本文件零判据字面量（缺省值由调用侧
//     config 注入，包内无默认）。
//   - 盈亏不对称纪律（skill B.12 前提标注）：胜率证据不替代 pnl 判据
//     ——WilsonLB 只进统计维分量，不单独定级。
package evladder

import "math"

// Regime 位掩码——窗覆盖维三 regime（up/sideways/down）。
const (
	RegimeUp       = 1 << 0
	RegimeSideways = 1 << 1
	RegimeDown     = 1 << 2
)

// 规模档序数——阶梯只管规模升降，dormant=无仓建议。
const (
	TierDormant = iota
	TierPaper
	TierProbe
	TierLiveSmall
	TierLiveScaled
)

var tierNames = []string{"dormant", "paper", "probe", "live_small", "live_scaled"}

// TierName 序数→机读名。
func TierName(t int) string {
	if t < 0 || t >= len(tierNames) {
		return "dormant"
	}
	return tierNames[t]
}

// TierRank 名→序数（未知名=−1）。
func TierRank(name string) int {
	for i, n := range tierNames {
		if n == name {
			return i
		}
	}
	return -1
}

// Stat 统计维输入——样本 N/依赖性检验/成本后期望。
// NaN=无样本如实缺（调用侧保证缺失不填 0）。
type Stat struct {
	ClosedN     int     // 窗内已平仓笔数（真簿）
	EntryDays   int     // 入场日聚类数（依赖性检验单元）
	Wins        int     // 胜数（WilsonLB 原料）
	WilsonLB    float64 // B.12 置信下界（Z=1.645 单侧）NaN=无样本
	MeanR       float64 // 聚类日均 R（成本后）NaN=无样本
	TStat       float64 // 聚类 t（依赖性检验主统计量）NaN=无样本
	NeedN       int     // evstat.NeedN 反解样本需求（−1=不可算）
	PaperDays   int     // 窗内纸面有效日数
	PaperNetUSD float64 // 窗内纸面净 pnl（成本后，含 fee/funding/swap）
	// RetDenomUSD ret_day 序列资本分母=样本日Σ在册资本聚类均值
	// （与 r_d 同批样本日——bot=equity_snap.investment 族日Σ均值；
	// strat 纸面=notional_usd 在册区间日Σ均值）。NaN=无样本/非
	// ret_day 口径（R/usd_day 不经此径——canonical 分母口径表）。
	RetDenomUSD float64
}

// Window 窗覆盖维输入——上行/下行/震荡三 regime 覆盖。
type Window struct {
	ActiveDays int // 窗内有证据活跃日数
	RegimeMask int // 覆盖 regime 位掩码（RegimeUp|Sideways|Down 子集）
}

// Time 时间维输入——连续存活+数据连续性+死亡史折扣。
type Time struct {
	SurvivalDays int // 首活至今日历天数
	WindowDays   int // 证据窗长（日）
	RetireEvents int // 族内退役/死亡事件计数（臂死过=证据打折）
}

// Cost 成本维输入——净期望口径（成本后非毛收益）。
type Cost struct {
	NetExpect float64 // 成本后净期望（$/日或 R/笔，口径随数据源）NaN=无样本
	NetPos    bool    // 净期望>0（有样本时）
	CostShare float64 // 成本占毛额比 NaN=不可算
}

// Input 四维证据全量输入。
type Input struct {
	Stat   Stat
	Window Window
	Time   Time
	Cost   Cost
}

// Thresh 全部判据阈值——config 键注入，包内零字面量。
type Thresh struct {
	MinClosedN    int     // L2+ 真簿最小平仓笔数
	MinEntryDays  int     // 聚类入场日下限（依赖性检验有效性）
	MinPaperDays  int     // L1 纸面最小有效日数
	MinRegimes    int     // L3+ 最少 regime 覆盖数（1-3）
	MinSurvivalD  int     // L3+ 最少连续存活天数
	MinActiveFrac float64 // 窗内活跃日占比下限（数据连续性）
	WilsonLBReq   float64 // L4 Wilson 下界门槛
	TStatReq      float64 // L4 聚类 t 门槛（依赖性检验显著性）
	UpHoldHours   int     // 升档滞回：连续建议帧首末墙钟跨度下限（小时，O-70500 墙钟裁定）
	CostCapLevel  int     // 净期望≤0 时建议档封顶序数（保守向）
}

// regimeCount 掩码中置位 regime 数。
func regimeCount(mask int) int {
	n := 0
	for m := mask; m != 0; m &= m - 1 {
		n++
	}
	return n
}

// activeFrac 窗内活跃日占比（WindowDays≤0=不可算→0 保守）。
func (in Input) activeFrac() float64 {
	if in.Time.WindowDays <= 0 {
		return 0
	}
	return float64(in.Window.ActiveDays) / float64(in.Time.WindowDays)
}

// Level 四维证据→等级 L0-L4（瀑布判定，先窗/时后统计——薄窗厚统计
// 仍封顶 L2，统计是最后一关不是前置）。
//
//	L0 无证据：真簿与纸面皆无有效样本
//	L1 paper 阳性：纸面净>0 达最小日数，无/不足真簿样本
//	L2 单窗 probe：真簿样本成立但 regime 覆盖/存活/连续性任一不足
//	L3 多 regime probe：窗覆盖+时间维达标，统计维未达 L4 门槛
//	L4 足额样本：统计维 WilsonLB∧TStat 双达标+窗覆盖+时间维全过
func Level(in Input, th Thresh) (int, []string) {
	var rs []string
	hasReal := in.Stat.ClosedN >= th.MinClosedN && in.Stat.EntryDays >= th.MinEntryDays
	hasPaper := in.Stat.PaperDays >= th.MinPaperDays
	if !hasReal && !hasPaper {
		return 0, []string{"L0: 真簿/纸面皆无有效样本"}
	}
	if !hasReal {
		if in.Stat.PaperNetUSD > 0 {
			return 1, []string{"L1: 纸面阳性（净>0 达标日数），真簿样本不足"}
		}
		return 0, []string{"L0: 纸面样本在但净≤0——无阳性证据"}
	}
	// 真簿证据成立——窗覆盖+时间维先卡（薄窗厚统计封顶 L2）。
	regN := regimeCount(in.Window.RegimeMask)
	winOK := regN >= th.MinRegimes &&
		in.Time.SurvivalDays >= th.MinSurvivalD &&
		in.activeFrac() >= th.MinActiveFrac
	if !winOK {
		rs = append(rs, "L2: 真簿样本成立，窗覆盖/存活/连续性不足")
		return 2, rs
	}
	// 统计维最后一关。
	statOK := !math.IsNaN(in.Stat.WilsonLB) && in.Stat.WilsonLB >= th.WilsonLBReq &&
		!math.IsNaN(in.Stat.TStat) && in.Stat.TStat >= th.TStatReq
	if statOK {
		return 4, []string{"L4: 四维全过——统计/窗覆盖/时间/成本达标"}
	}
	rs = append(rs,
		"L3: 窗覆盖+时间维达标，统计维未达 L4 门槛（WilsonLB/TStat 不足或样本薄）")
	return 3, rs
}

// Suggest 证据等级→规模档建议（L0-L4→dormant..live_scaled）。
// 成本维硬闸：净期望≤0 且真簿样本成立→建议封顶 CostCapLevel
// （证据变坏自动降级向；NaN=无样本不封）。
func Suggest(level int, in Input, th Thresh) int {
	t := level // L0→dormant L1→paper L2→probe L3→live_small L4→live_scaled
	if t > TierLiveScaled {
		t = TierLiveScaled
	}
	if level >= 2 && !math.IsNaN(in.Cost.NetExpect) && !in.Cost.NetPos && t > th.CostCapLevel {
		t = th.CostCapLevel
	}
	return t
}

// HoldWin 升档滞回窗证据（O-70500 业主裁定=滞回以墙钟窗口为准）——
// 连续建议≥目标档帧的首末跨度；Frames=连拍计数=证据注记非判据
// （帧频由指纹闸驱动 ~5min/帧，拍数语义墙钟强度失真两数量级——
// KB hysteresis-beats-not-wallclock 实证）。
type HoldWin struct {
	Frames int   // 连续建议帧数（含当前帧——注记位，非判据）
	SpanS  int64 // 首末帧墙钟跨度秒（最老合格帧ts→当前帧ts；判据原料）
}

// NextTier 滞回态机——升档须连续建议≥目标档且首末帧跨≥UpHoldHours
// 小时墙钟（O-70500：生产帧频~5-10min 指纹驱动，「连续3拍」名义60h
// 实然~15min 形同虚设——裁定改墙钟语义）；降档单拍即从谏
// （不对称=保守向）。prev=-1 表示无前建议（首跑直通）。
func NextTier(prev, target int, hold HoldWin, th Thresh) int {
	if prev < 0 {
		return target
	}
	if target > prev {
		if hold.SpanS >= int64(th.UpHoldHours)*3600 {
			return target
		}
		return prev
	}
	return target // target<=prev 直通（降档敏感）
}
