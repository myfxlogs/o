// allocshadow_note.go —— shadow 分配帧文面+指纹（工单O-60750）。
// 机读契约（canonical §3）：行首「v=<fp> nav=<usd> sh=<Σ> act=<Σ>
// d=<Σ> over=<n> under=<n>」+ 族段「 | 」分隔，段按 |d| 降序榜排；
// 族段=「fam=<key> lvl=<n> tr=<tier> sh=<usd> act=<usd> d=<usd>
// bnd=<csv|-> ven=<csv> clu=<c|->[,over][,under][,eq]」空格分字段。
// NaN 如实「nan」不虚构 0（rcpF 同源口径）。
package main

import (
	"fmt"
	"math"
	"strings"

	"o/internal/portfolio/allocshadow"
	"o/internal/portfolio/evladder"
)

// ashRow 单族帧行原料。
type ashRow struct {
	out     allocshadow.Out
	lvl     int
	tier    int      // 实然档序数（evlSubj.act 同口径）
	act     float64  // 实配 USD（NaN=不可读如实缺）
	diff    float64  // sh−act（act NaN→NaN 排榜尾不虚构差值）
	venues  []string // 实配 venue 集（空=ven_miss 豁免）
	cluster string   // corr.cluster（空=独簇）
}

// ashTag over/under/eq 榜位词（|d|<1 USD=eq——亚元差不当榜）。
func ashTag(d float64) string {
	switch {
	case math.IsNaN(d):
		return ""
	case d >= 1:
		return "under" // 应配>实配=欠配
	case d <= -1:
		return "over" // 实配>应配=超配
	}
	return "eq"
}

// ashSeg 单族段——空格分字段（key/venue/cluster 不含空格/竖线安全，
// 同 alloc_inputs/evidence_ladder 契约形）。
func ashSeg(r ashRow) string {
	bnd := "-"
	if len(r.out.BoundBy) > 0 {
		bnd = strings.Join(r.out.BoundBy, ",")
	}
	ven, clu := "-", "-"
	if len(r.venues) > 0 {
		ven = strings.Join(r.venues, ",")
	}
	if r.cluster != "" {
		clu = r.cluster
	}
	tag := ashTag(r.diff)
	if tag != "" {
		tag = "," + tag
	}
	return fmt.Sprintf("fam=%s lvl=%d tr=%s sh=%s act=%s d=%s bnd=%s ven=%s clu=%s%s",
		r.out.Key, r.lvl, evladder.TierName(r.tier), rcpF(r.out.ShouldUSD),
		rcpF(r.act), rcpF(r.diff), bnd, ven, clu, tag)
}

// ashFPPart 指纹段——应配/实配/级/bnd 全入纹（读数变=纹变自报）。
func ashFPPart(r ashRow) string {
	return fmt.Sprintf("%s|%d|%s|%s|%s|%s", r.out.Key, r.lvl,
		rcpF(r.out.ShouldUSD), rcpF(r.act),
		rcpF(r.diff), strings.Join(r.out.BoundBy, ","))
}

// ashNote 全行文面——头注 v/nav/Σ 三段+族段「 | 」+insuff 尾段。
func ashNote(fp string, nav float64, rows []ashRow, insuff []string) string {
	var sh, act, d float64
	over, under := 0, 0
	for _, r := range rows {
		sh += r.out.ShouldUSD
		if !math.IsNaN(r.act) {
			act += r.act
		}
		if !math.IsNaN(r.diff) {
			d += r.diff
		}
		switch ashTag(r.diff) {
		case "over":
			over++
		case "under":
			under++
		}
	}
	segs := make([]string, 0, len(rows))
	for _, r := range rows {
		segs = append(segs, ashSeg(r))
	}
	tail := ""
	if len(insuff) > 0 {
		tail = " | insuff=" + strings.Join(insuff, ",")
	}
	return fmt.Sprintf("v=%s nav=%s sh=%s act=%s d=%s over=%d under=%d %s%s",
		fp, rcpF(nav), rcpF(sh), rcpF(act), rcpF(d), over, under,
		strings.Join(segs, " | "), tail)
}
