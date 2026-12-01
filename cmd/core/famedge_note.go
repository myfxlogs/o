// famedge_note.go —— 族证据账量表纯函数/文面件（工单O-52776）：
// 判读词/止损分/窗日序/族间相关/指纹件/一行 note 渲染——零 DB，
// 表驱动单测覆盖（判读四态+缺段降级+相关对）。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/evstat"
	"o/internal/platform/legset"
)

// famEdgeVerdict 判读词=证据标签非判据（禁接任何闸——canon 硬停止条）。
func famEdgeVerdict(closed, entryDays int, lb, ub float64) string {
	if closed < 30 || entryDays < 15 {
		return "证据不足"
	}
	if lb > 0 {
		return "真簿下界>0"
	}
	if ub < 0 {
		return "真簿上界<0"
	}
	return "未分胜负"
}

// famEdgeStopFrac 止损分单源：app_config lifecycle.dir.stop_frac，
// 缺省 legset.DirStopDefFrac（dirpaper/dirtrig/dir_gate 同键同源）。
func famEdgeStopFrac(cfg *config.Client) float64 {
	if cfg != nil {
		if v, err := cfg.GetFloat("lifecycle.dir.stop_frac"); err == nil && v > 0 {
			return v
		}
	}
	return legset.DirStopDefFrac
}

func famEdgeDays(start, end time.Time) []string {
	var out []string
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

// famEdgePairs 族间相关——任意两族纸簿 {r_d} 共同日≥10 出 Pearson+FisherZ。
func famEdgePairs(outs []famEdgeFam) []famEdgePair {
	var out []famEdgePair
	for i := 0; i < len(outs); i++ {
		for j := i + 1; j < len(outs); j++ {
			a, b := outs[i].paper, outs[j].paper
			if a == nil || b == nil {
				continue
			}
			var days []string
			for d := range a.rdMap {
				if _, ok := b.rdMap[d]; ok {
					days = append(days, d)
				}
			}
			if len(days) < famEdgeCorrDays {
				continue
			}
			sort.Strings(days)
			xs := make([]float64, len(days))
			ys := make([]float64, len(days))
			for k, d := range days {
				xs[k], ys[k] = a.rdMap[d], b.rdMap[d]
			}
			r := evstat.Pearson(xs, ys)
			out = append(out, famEdgePair{a: outs[i].name, b: outs[j].name,
				r: r, z: evstat.FisherZ(r, len(days))})
		}
	}
	return out
}

func famEdgeFPPart(o famEdgeFam) string {
	p, r := "?", "?"
	if o.paper != nil {
		p = fmt.Sprintf("pN%d|ps%.6g|pm%.6g|pt%.6g", o.paper.nDays, o.paper.sumUSD, o.paper.mean, o.paper.t)
	}
	if o.real != nil {
		r = fmt.Sprintf("rC%d|rD%d|rsr%.6g|rmr%.6g", o.real.closed, o.real.entryDays, o.real.sumR, o.real.meanR)
	}
	return o.name + "|" + p + "|" + r
}

func famF2(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "?"
	}
	return fmt.Sprintf("%.2f", v)
}

func famF3(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "?"
	}
	return fmt.Sprintf("%.3f", v)
}

// famPct 百分数读数（v=小数比；NaN/Inf→"?"）。
func famPct(v float64, prec int) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "?"
	}
	if prec == 1 {
		return fmt.Sprintf("%.1f%%", v*100)
	}
	return fmt.Sprintf("%.2f%%", v*100)
}

func famEdgePaperText(p *famEdgePaperSec) string {
	if p == nil {
		return "纸簿?"
	}
	top2 := "n/a"
	if !math.IsNaN(p.top2) {
		top2 = famPct(p.top2, 1)
	}
	return fmt.Sprintf("纸簿 N日=%d 日均=%s 日sd=%s t=%s LB95=%s Σ=$%.2f 头2日占=%s 空头占=%s 件=%d",
		p.nDays, famPct(p.mean, 2), famPct(p.sd, 2), famF2(p.t), famPct(p.lb, 2),
		p.sumUSD, top2, famPct(p.shortPC, 1), p.nStrat)
}

func famEdgeRealText(r *famEdgeRealSec) string {
	if r == nil {
		return "真簿?｜判读=?"
	}
	need := fmt.Sprintf("%d笔", r.needN)
	if r.needN < 0 {
		need = "∞笔"
	}
	return fmt.Sprintf("真簿 平=%d 入场日=%d 均R=%s t=%s LB95=%s 胜=%d/%d 胜率下界=%s ΣR=%.2f Σ=$%.2f 还需≈%s｜判读=%s",
		r.closed, r.entryDays, famF3(r.meanR), famF2(r.tR), famF3(r.lbR),
		r.wins, r.closed, famF3(r.winLB), r.sumR, r.sumUSD, need, r.verdict)
}

// famEdgeNote 族证据账一行（段间「‖」；任一段读败=该段「?」不炸帧——
// 缺段降级同 moneyDist 律）。
func famEdgeNote(fp string, outs []famEdgeFam, pairs []famEdgePair) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "v=%s 族证据账: ", fp)
	for i, o := range outs {
		if i > 0 {
			sb.WriteString(" ‖ ")
		}
		fmt.Fprintf(&sb, "%s｜%s｜%s", o.name, famEdgePaperText(o.paper), famEdgeRealText(o.real))
	}
	sb.WriteString(" ‖ 相关: ")
	if len(pairs) == 0 {
		sb.WriteString("n/a")
	} else {
		for i, p := range pairs {
			if i > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "%s~%s r=%s Z=%s", p.a, p.b, famF3(p.r), famF2(p.z))
		}
	}
	sb.WriteString(" ——证据非判据（策略评估与仓位 skill ⑤；12-14 三证对拍 #25524 证(a)读面）")
	return sb.String()
}
