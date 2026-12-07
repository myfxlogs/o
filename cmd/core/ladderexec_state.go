// ladderexec_state.go —— 规模阶梯 active 七档状态机纯函数面
// （工单O-70510 C2——canonical 档源=evidence_ladder shadow 输出唯一
// 真源，禁重算证据；本文件零 IO 零 DB）。
//
//	七档词表（主控计划 C2 行钦定）：dormant/paper/probe/live_small/
//	live_scaled/cooling/retired——前五档=阶梯 sug 档镜像（升档须
//	O-70500 墙钟滞回已含），cooling=降档后防抖冷却（升档窗内冻结），
//	retired=退役档（gate.kill 停开仓——存量仓处置归既有
//	lifecycle/guard 路径不并本票）。
//	封顶律：真簿样本不足族（lvl≤2）有效档永≤probe——不因短期盈利
//	放大；cap 绝对值=min(分配器应配, alloc_inputs 容量硬线,
//	riskunit 帽)——三线只压不抬，缺席线=豁免不编值（allocshadow
//	同律），唯应配线缺席=禁升档（无分母不虚构分配）。
package main

import (
	"math"

	"o/internal/portfolio/evladder"
)

// 执档名——与 evladder.TierName 同词表序数映射（0-4），cooling/
// retired=阶梯外两态（档源=evidence_ladder 只产五档）。
const (
	lxDormant    = "dormant"
	lxPaper      = "paper"
	lxProbe      = "probe"
	lxLiveSmall  = "live_small"
	lxLiveScaled = "live_scaled"
	lxCooling    = "cooling"
	lxRetired    = "retired"
)

// lxTierRank 执档→序数（cooling/retired=阶梯外——判序只用五档
// 序数，冷却/退役走专属迁移支不入序数比较；档名↔序数编解码件
// 在 ladderexec_note.go）。
func lxTierRank(name string) int { return evladder.TierRank(name) }

// lxStateOf 序数→档名（0-4 五档；越界=dormant 保守向）。
func lxStateOf(rank int) string {
	if rank < 0 || rank > evladder.TierLiveScaled {
		return lxDormant
	}
	return evladder.TierName(rank)
}

// lxEffTier 有效档——封顶律执行点：sug 档与 lvl 隐含档取小。
// lvl≤2=真簿样本不足→永≤probe(2)；lvl=3→≤live_small(3)；
// lvl≥4→≤live_scaled(4)。返回 rank 0-4。
func lxEffTier(sugRank, lvl int) int {
	cap := 2 // 样本不足默认封顶 probe
	if lvl >= 3 {
		cap = 3
	}
	if lvl >= 4 {
		cap = 4
	}
	if sugRank > cap {
		return cap
	}
	if sugRank < 0 {
		return 0
	}
	return sugRank
}

// lxBounds cap 三线原料——每线独立缺席语义（should=唯一必需线，
// 余两线缺席=豁免不编值）。
//
//	ShouldUSD/ShouldOK=alloc_shadow 应配（OK=false=帧缺/族缺/NaN——
//	  升档禁行，降档仍走 probeUSD 兜底收紧）；
//	AllocCapUSD/AllocOK=alloc_inputs cap= 容量硬线（q=ok 才算数）；
//	RiskcapUSD/RiskOK=riskunit.fam f_active 帽反解 USD（f 缺=豁免）。
type lxBounds struct {
	ShouldUSD   float64
	ShouldOK    bool
	AllocCapUSD float64
	AllocOK     bool
	RiskcapUSD  float64
	RiskOK      bool
}

// lxBoundMin 三线取小——只压不抬；OK=false 的线不入 min（豁免）。
// should 线不在此——由调用侧按升/降档分支处理（升档必需）。
func (b lxBounds) minExShould() (float64, bool) {
	m, any := math.Inf(1), false
	if b.AllocOK && b.AllocCapUSD > 0 {
		m = math.Min(m, b.AllocCapUSD)
		any = true
	}
	if b.RiskOK && b.RiskcapUSD > 0 {
		m = math.Min(m, b.RiskcapUSD)
		any = true
	}
	return m, any
}

// lxCapUSD 执档→cap USD——tierBase 为档基线（dormant/paper/probe
// 三档同封顶 probeUSD——「样本不足永封顶 probe」spec 钉件：probe
// 级开仓=证据采集面，新族/弱证族靠探针仓攒证据，cap=0 会永冻
// 证据环；retired 不入本函——退役档 cap=0+gate.kill 由 beat 写径
// 直落不经档基线）。三线只压不抬：alloc/risk 界对全档生效，
// should 应配线只约束 live 档（probe 级=采集预算非分配额——
// 应配=0 的 dormant 族若吃 should 线=永冻证据环，spec 封顶律
// 原义=cap≤probe 非 cap=0）。
// 返回 (usd, refuse)——refuse≠""=本拍拒执行原因（留拒因行原料）。
// upgrade=true=本拍为升向判定（should 缺席即拒）；false=降向/平档
// （live 目标档 should 缺席→probeUSD 兜底收紧不编应配）。
func lxCapUSD(tierRank int, probeUSD float64, b lxBounds, upgrade bool) (float64, string) {
	var base float64
	switch {
	case tierRank <= lxTierRank(lxProbe):
		base = probeUSD // dormant/paper/probe 同封顶——probe 级=证据采集面
	default: // live_small/live_scaled——三线上界定值
		base = math.Inf(1)
	}
	if math.IsInf(base, 1) {
		// live 档：应配线是唯一必需原料。
		if !b.ShouldOK || !(b.ShouldUSD > 0) || math.IsNaN(b.ShouldUSD) {
			if upgrade {
				return 0, "should_missing"
			}
			base = probeUSD // 降向兜底=probe 级收紧（不编应配值）
		} else {
			base = b.ShouldUSD
		}
	}
	m, any := b.minExShould()
	if any && base > m {
		base = m
	}
	if base < 0 || math.IsNaN(base) {
		base = 0 // 非负界——负/NaN 不落册
	}
	return base, ""
}

// lxAct 动作词表——量表 act= 段机读值。
const (
	lxActHold   = "hold"
	lxActUp     = "up"
	lxActDown   = "dn"
	lxActKill   = "kill"
	lxActRefuse = "refuse"
	lxActRevive = "revive"
)

// lxDecision 单族单拍判定产出——next=目标执档（含 cooling/retired），
// capUSD=目标帽，act=动作词，why=拒因/判词原料。
type lxDecision struct {
	Next   string
	CapUSD float64
	Act    string
	Why    string
	// 内部判定原料（beat 落账/对照帧用）
	SugRank  int
	EffRank  int
	CurTier  int // 当前执档对应五档序数（cooling/retired=-1）
	CurState string
	CurCap   float64
	HasState bool
	HasCap   bool
	Kill     bool
}

// lxNext 单族迁移判定——纯函数零 IO。
//
//	in：st=当前执档存储串（""=未管）、stt=入档 epoch、sugRank=阶梯
//	sug 档序数（-1=帧缺段跳过）、lvl=阶梯 lvl、kill=gate.kill 现值、
//	now=当前 epoch、probeUSD/cooldownSec/retireSec/bounds 参数。
//
//	迁移律：kill∨retired 锁态（kill 真=retired cap=0；retired 仅
//	kill 清∧sugEff≥probe 复活）；dormant 滞留≥retireSec→retired；
//	cooling=降档冷却（dwell 满采纳 sugEff/再降即收紧/升平冻结）；
//	常态 sugEff>cur 升档（should 缺席=refuse）/sugEff<cur 降档即收
//	进 cooling/平=hold（cap 随三线漂移重算）。
func lxNext(st string, stt int64, sugRank, lvl int, kill bool,
	now int64, probeUSD float64, cooldownSec, retireSec int64,
	b lxBounds) lxDecision {
	d := lxDecision{CurState: st, SugRank: sugRank, Kill: kill}
	if sugRank < 0 {
		// 帧缺段——无新证据不动（hold 原档；CapUSD=NaN=保原帽
		// 哨兵，beat 侧携 cur 值不写 0——缺席证据不杀存量帽）。
		return lxDecision{Next: lxHoldState(st), Act: lxActHold,
			Why: "frame_absent", CapUSD: math.NaN()}
	}
	eff := lxEffTier(sugRank, lvl)
	d.EffRank = eff
	effState := lxStateOf(eff)

	// 退役锁态——kill 在=retired 恒态（含已 retired 幂等）。
	if kill {
		return lxDecision{Next: lxRetired, Act: lxActKill, Why: "gate_kill",
			SugRank: sugRank, EffRank: eff, Kill: true}
	}
	curName, holdRank, ok := lxParseState(st)
	if !ok {
		curName, holdRank = "", -1 // 未管/异形=从零起算
	}
	d.CurState = curName
	if curName == lxRetired {
		// retired 复活径：kill 已清（上支已判）∧sugEff≥probe→复归档。
		if eff >= lxTierRank(lxProbe) {
			cap, ref := lxCapUSD(eff, probeUSD, b, true)
			if ref != "" {
				return lxDecision{Next: lxRetired, Act: lxActRefuse, Why: ref,
					SugRank: sugRank, EffRank: eff}
			}
			return lxDecision{Next: effState, CapUSD: cap, Act: lxActRevive,
				Why: "kill_cleared_evidence_back", SugRank: sugRank, EffRank: eff}
		}
		return lxDecision{Next: lxRetired, Act: lxActHold, Why: "retired_hold",
			SugRank: sugRank, EffRank: eff}
	}

	// 当前档对应序数——cooling 持 holdRank，其余五档=自身序数。
	curRank := -1
	if curName == lxCooling {
		curRank = holdRank
	} else {
		curRank = lxTierRank(curName)
	}
	d.CurTier = curRank

	// dormant 滞留→retired（退役窗判定——仅当常态 dormant 满窗）。
	if curName == lxDormant && curRank == lxTierRank(lxDormant) &&
		eff == lxTierRank(lxDormant) && stt > 0 && now-stt >= retireSec {
		return lxDecision{Next: lxRetired, Act: lxActKill, Why: "dormant_retire",
			SugRank: sugRank, EffRank: eff}
	}

	// 首见/未管——直接落 sugEff 档（证据侧滞回已把关，cap 照算）。
	if curName == "" {
		cap, ref := lxCapUSD(eff, probeUSD, b, eff > 0)
		if ref != "" {
			// 首见升档拒——落 dormant 档记拒因，帽=probe 级封顶
			// （dormant 档基线——拒升不冻采集面）。
			dcap, _ := lxCapUSD(lxTierRank(lxDormant), probeUSD, b, false)
			return lxDecision{Next: lxDormant, CapUSD: dcap, Act: lxActRefuse, Why: ref,
				SugRank: sugRank, EffRank: eff}
		}
		return lxDecision{Next: effState, CapUSD: cap,
			Act: lxActHold, Why: "first_seen", SugRank: sugRank, EffRank: eff}
	}

	// cooling 支——持档冻结：dwell 满→采纳 sugEff；未满→
	// sugEff 降→即收紧（重算冷却起点=最新降档时刻），升/平→hold。
	// 冷却期帽=持档基线重算（降档已落的帽随三线漂移——界是权威）。
	if curName == lxCooling {
		holdCap, _ := lxCapUSD(curRank, probeUSD, b, false)
		if now-stt >= cooldownSec {
			cap, ref := lxCapUSD(eff, probeUSD, b, eff > curRank)
			if ref != "" {
				return lxDecision{Next: lxStateString(lxCooling, curRank),
					CapUSD: holdCap, Act: lxActRefuse, Why: ref,
					SugRank: sugRank, EffRank: eff}
			}
			return lxDecision{Next: effState, CapUSD: cap,
				Act: lxActHold, Why: "cooldown_done", SugRank: sugRank, EffRank: eff}
		}
		if eff < curRank {
			// 冷却中再降——对称收紧即从谏（不等窗）。
			cap, _ := lxCapUSD(eff, probeUSD, b, false)
			return lxDecision{Next: lxStateString(lxCooling, eff), CapUSD: cap,
				Act: lxActDown, Why: "cooldown_further_dn", SugRank: sugRank, EffRank: eff}
		}
		return lxDecision{Next: lxStateString(lxCooling, curRank), CapUSD: holdCap,
			Act: lxActHold, Why: "cooldown_hold", SugRank: sugRank, EffRank: eff}
	}

	// 常态五档——升降判定。
	switch {
	case eff > curRank:
		cap, ref := lxCapUSD(eff, probeUSD, b, true)
		if ref != "" {
			// 升档拒——持原档，帽=原档基线重算（拒升不动存量帽
			// 语义——三线漂移仍跟，界是权威）。
			ccap, _ := lxCapUSD(curRank, probeUSD, b, false)
			return lxDecision{Next: curName, CapUSD: ccap, Act: lxActRefuse, Why: ref,
				SugRank: sugRank, EffRank: eff}
		}
		return lxDecision{Next: effState, CapUSD: cap, Act: lxActUp,
			Why: "tier_up", SugRank: sugRank, EffRank: eff}
	case eff < curRank:
		// 降档对称收紧——cap 即算即落，态= cooling:<eff> 起冷却。
		cap, _ := lxCapUSD(eff, probeUSD, b, false)
		return lxDecision{Next: lxStateString(lxCooling, eff), CapUSD: cap,
			Act: lxActDown, Why: "tier_dn", SugRank: sugRank, EffRank: eff}
	default:
		// 平档——cap 随三线漂移重算（应配变=cap 变，hold 态不升不降）。
		cap, ref := lxCapUSD(eff, probeUSD, b, false)
		if ref != "" {
			return lxDecision{Next: curName, Act: lxActRefuse, Why: ref,
				SugRank: sugRank, EffRank: eff}
		}
		return lxDecision{Next: curName, CapUSD: cap, Act: lxActHold,
			Why: "same_tier", SugRank: sugRank, EffRank: eff}
	}
}
