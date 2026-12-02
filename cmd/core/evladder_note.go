// evladder_note.go —— 阶梯 shadow 量表文面+滞回史解析（工单O-54608）。
// 机读契约：段=「fam=<key> k=v …」空格分字段，段间「 | 」分隔，
// 行首「v=<fp>」指纹（gaugeDue 同纹抑闸复用）；hist 解析只认本契约
// 字段，异形行跳过不断史（旧格式行=无该段→按族缺席处理）。
package main

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"o/internal/portfolio/evladder"
)

// evlF 浮点格式化——NaN/Inf 如实「nan」不虚构 0。
func evlF(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "nan"
	}
	return strconv.FormatFloat(v, 'g', 4, 64)
}

// evlSeg 单族段（k=v 空格分字段——key 含冒号不含空格/竖线安全）。
func evlSeg(r evlRow) string {
	in := r.in
	return fmt.Sprintf("fam=%s lvl=%d act=%s rsug=%s sug=%s n=%d/%d w=%d wl=%s t=%s mr=%s nn=%d reg=%d/%d ad=%d surv=%d dead=%d frac=%s net=%s pd=%d pnet=%s",
		r.key, r.level, evladder.TierName(r.act), evladder.TierName(r.rawSug),
		evladder.TierName(r.sug),
		in.Stat.ClosedN, in.Stat.EntryDays, in.Stat.Wins, evlF(in.Stat.WilsonLB),
		evlF(in.Stat.TStat), evlF(in.Stat.MeanR), in.Stat.NeedN,
		regimeOnes(in.Window.RegimeMask), 3, in.Window.ActiveDays,
		in.Time.SurvivalDays, in.Time.RetireEvents, evlF(activeFracOf(in)),
		evlF(in.Cost.NetExpect), in.Stat.PaperDays, evlF(in.Stat.PaperNetUSD))
}

func regimeOnes(mask int) int {
	n := 0
	for m := mask; m != 0; m &= m - 1 {
		n++
	}
	return n
}

func activeFracOf(in evladder.Input) float64 {
	if in.Time.WindowDays <= 0 {
		return math.NaN()
	}
	return float64(in.Window.ActiveDays) / float64(in.Time.WindowDays)
}

// evlFPPart 指纹段——判级+建议+关键统计维全入纹（证据变=纹变自报）。
func evlFPPart(r evlRow) string {
	in := r.in
	return fmt.Sprintf("%s|%d|%d|%d|%d|%d/%d|%s|%s|%s|%d|%d|%d|%d|%s|%s",
		r.key, r.level, r.act, r.rawSug, r.sug,
		in.Stat.ClosedN, in.Stat.EntryDays, evlF(in.Stat.WilsonLB),
		evlF(in.Stat.TStat), evlF(in.Stat.MeanR), regimeOnes(in.Window.RegimeMask),
		in.Window.ActiveDays, in.Time.SurvivalDays, in.Time.RetireEvents,
		evlF(in.Cost.NetExpect), evlF(in.Stat.PaperNetUSD))
}

// evlNote 全行文面——v=指纹前缀 + 族段「 | 」连接。
func evlNote(fp string, rows []evlRow) string {
	segs := make([]string, 0, len(rows))
	for _, r := range rows {
		segs = append(segs, evlSeg(r))
	}
	return "v=" + fp + " " + strings.Join(segs, " | ")
}

// evlParseSegs note→族键→k=v 字段图（跳过 v= 前缀与异形段）。
func evlParseSegs(note string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, seg := range strings.Split(note, " | ") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		if strings.HasPrefix(seg, "v=") { // 首段=v=指纹+fam 同段——剥前缀留字段
			i := strings.IndexByte(seg, ' ')
			if i < 0 {
				continue
			}
			seg = seg[i+1:]
		}
		fields := strings.Fields(seg)
		if len(fields) == 0 {
			continue
		}
		kv := map[string]string{}
		for _, f := range fields {
			if i := strings.IndexByte(f, '='); i > 0 {
				kv[f[:i]] = f[i+1:]
			}
		}
		if fam, ok := kv["fam"]; ok {
			out[fam] = kv
		}
	}
	return out
}

// evlHistory 滞回史——读末 12 行本票量表（新→旧）：prev=最近一次
// sug 终档（无史=-1 首跑直通）；streak=连续 rsug≥target 的拍数
// （族缺席/异形=断 streak 保守向）。返回供 NextTier。
func (c coreService) evlHistory(ctx context.Context, key string, target, upHold int) (int, int) {
	rows, err := c.pool.Query(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='evidence_ladder'
		ORDER BY id DESC LIMIT 12`)
	if err != nil {
		return -1, 0
	}
	defer rows.Close()
	prev, streak := -1, 0
	for rows.Next() {
		var note string
		if err := rows.Scan(&note); err != nil {
			break
		}
		seg, ok := evlParseSegs(note)[key]
		if !ok {
			break // 族缺席=史断
		}
		rsug := evladder.TierRank(seg["rsug"])
		if prev < 0 {
			prev = evladder.TierRank(seg["sug"])
		}
		if streak >= upHold {
			break // 已够升档确认拍数
		}
		if rsug >= target {
			streak++
		} else {
			break
		}
	}
	return prev, streak
}
