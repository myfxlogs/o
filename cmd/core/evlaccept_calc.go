// evlaccept_calc.go —— 阶梯验收审计纯复算面（O-60490；口径=
// docs/designs/evidence-ladder-acceptance.md §1）——段字段重建 Input/
// 滞回史内存孪生/异字段对拍/旗标词表产源。全纯函数零 DB 依赖。
package main

import (
	"math"
	"strconv"
	"strings"

	"o/internal/portfolio/evladder"
)

// evlFrame 量表帧史行（新→旧）——id=行序（严格早于判据同旧 id 序）、
// ts=unix 秒（墙钟判据原料），segs=族键→k=v 图（evlParseSegs 产物——
// 帧频由指纹闸驱动非定拍）。
type evlFrame struct {
	id   int64
	ts   int64
	segs map[string]map[string]string
}

// evlHistOf 滞回史复算——evlHistory 的内存孪生（O-70500 墙钟裁定：
// 判据=连续 rsug≥target 帧首末跨度≥th.UpHoldHours，Frames 连拍数
// 退为注记非判据；族缺席/异形=断连保守向）。frames=严格早于被审帧
// 的历史行新→旧；nowTS=被审帧自身 ts（当前帧=滞回窗末帧）。
// 返回 prev=首个命中段 sug、hold=滞回窗证据供 NextTier。
func evlHistOf(frames []evlFrame, key string, target int, nowTS int64, th evladder.Thresh) (int, evladder.HoldWin) {
	prev, hold := -1, evladder.HoldWin{}
	firstTS := nowTS // 零连拍=当前帧自成首末（span=0 恒拦升）
	need := int64(th.UpHoldHours) * 3600
	for _, f := range frames {
		seg, ok := f.segs[key]
		if !ok {
			break // 族缺席=连断
		}
		rSug := evladder.TierRank(seg["rsug"])
		if prev < 0 {
			prev = evladder.TierRank(seg["sug"])
		}
		if rSug < target {
			break // 非≥target=连断
		}
		hold.Frames++
		firstTS = f.ts // 本帧合格——首帧候选向老推进
		if nowTS-firstTS >= need {
			hold.SpanS = nowTS - firstTS
			hold.Frames++ // +当前帧（注记位）
			return prev, hold
		}
	}
	hold.SpanS = nowTS - firstTS
	hold.Frames++ // +当前帧（注记位）
	return prev, hold
}

// evlSegIn 段字段→Input 重建——NaN 原样不虚构；WindowDays=cfg 同源值；
// RegimeMask=低位 reg 置一（Level 只消费置位数，掩码形状无关）；
// frac 舍入值不复用（activeFracOf 由 ad/windowDay 重算）。
func evlSegIn(kv map[string]string, cfg evladderCfg) evladder.Input {
	var in evladder.Input
	in.Time.WindowDays = cfg.windowDay
	in.Stat.ClosedN, in.Stat.EntryDays = evlPair(kv["n"])
	in.Stat.Wins = atoiOr(kv["w"], 0)
	in.Stat.WilsonLB = atofOr(kv["wl"], math.NaN())
	in.Stat.TStat = atofOr(kv["t"], math.NaN())
	in.Stat.MeanR = atofOr(kv["mr"], math.NaN())
	in.Stat.NeedN = atoiOr(kv["nn"], -1)
	in.Stat.PaperDays = atoiOr(kv["pd"], 0)
	in.Stat.PaperNetUSD = atofOr(kv["pnet"], 0)
	regN, _ := evlPair(kv["reg"])
	in.Window.RegimeMask = (1 << regN) - 1
	in.Window.ActiveDays = atoiOr(kv["ad"], 0)
	in.Time.SurvivalDays = atoiOr(kv["surv"], 0)
	in.Time.RetireEvents = atoiOr(kv["dead"], 0)
	in.Cost = evlNetCost(atofOr(kv["net"], math.NaN()))
	return in
}

func evlPair(s string) (int, int) {
	a, b, _ := strings.Cut(s, "/")
	return atoiOr(a, 0), atoiOr(b, 0)
}

func atoiOr(s string, def int) int {
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	return def
}

func atofOr(s string, def float64) float64 {
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v
	}
	return def
}

// evlRecomputeFam 单族单帧复算对拍——重建 Input→Level/Suggest/NextTier
// 重走，对拍 emitted lvl/rsug/sug；ok=false=段解析异常（对拍目标异形）。
// hist=严格早于本帧的历史帧（新→旧），frameTS=被审帧自身 ts。
// 返回：fields=异字段 csv（空=match）, in=重建输入（旗标原料）。
func evlRecomputeFam(kv map[string]string, hist []evlFrame, frameTS int64, cfg evladderCfg) (fields []string, in evladder.Input, ok bool) {
	in = evlSegIn(kv, cfg)
	lvl, _ := evladder.Level(in, cfg.th)
	raw := evladder.Suggest(lvl, in, cfg.th)
	prev, hold := evlHistOf(hist, kv["fam"], raw, frameTS, cfg.th)
	sug := evladder.NextTier(prev, raw, hold, cfg.th)
	lv, err := strconv.Atoi(kv["lvl"])
	rs, su := evladder.TierRank(kv["rsug"]), evladder.TierRank(kv["sug"])
	if err != nil || rs < 0 || su < 0 {
		return nil, in, false
	}
	if lv != lvl {
		fields = append(fields, "lvl")
	}
	if rs != raw {
		fields = append(fields, "rsug")
	}
	if su != sug {
		fields = append(fields, "sug")
	}
	return fields, in, true
}

// evlSegFlags 末帧旗标——mi=missing_input（输入完整性缺口）；
// eg=evidence_gap（距达标缺口——词表归 canonical §3）。
func evlSegFlags(in evladder.Input, th evladder.Thresh) (mi, eg []string) {
	hasReal := in.Stat.ClosedN >= th.MinClosedN && in.Stat.EntryDays >= th.MinEntryDays
	if in.Stat.ClosedN > 0 && (math.IsNaN(in.Stat.WilsonLB) ||
		math.IsNaN(in.Stat.TStat) || math.IsNaN(in.Stat.MeanR)) {
		mi = append(mi, "stat_nan")
	}
	if math.IsNaN(in.Cost.NetExpect) {
		mi = append(mi, "cost_nan")
	}
	if !hasReal {
		eg = append(eg, "real_thin")
	}
	if in.Stat.PaperDays < th.MinPaperDays {
		eg = append(eg, "paper_thin")
	} else if in.Stat.PaperNetUSD <= 0 {
		eg = append(eg, "paper_neg")
	}
	if regimeOnes(in.Window.RegimeMask) < th.MinRegimes {
		eg = append(eg, "regime_thin")
	}
	if in.Time.SurvivalDays < th.MinSurvivalD {
		eg = append(eg, "surv_thin")
	}
	if activeFracOf(in) < th.MinActiveFrac {
		eg = append(eg, "frac_thin")
	}
	if hasReal && (math.IsNaN(in.Stat.WilsonLB) || in.Stat.WilsonLB < th.WilsonLBReq ||
		math.IsNaN(in.Stat.TStat) || in.Stat.TStat < th.TStatReq) {
		eg = append(eg, "stat_thin")
	}
	if hasReal && !math.IsNaN(in.Cost.NetExpect) && in.Cost.NetExpect <= 0 {
		eg = append(eg, "cost_neg")
	}
	return mi, eg
}
