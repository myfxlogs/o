// allocin_note.go —— 引擎输入卡量表文面+指纹（工单O-54616）。
// 机读契约：行首「v=<fp> nav=<usd>」+ 族段「 | 」分隔；族段=
// 「fam=<key> act=<n>」+六维「<dim>=<v1>:<v2>:…:<q>」冒号联字段
// （quality 四态末位机读——ok/unknown/insufficient/stale）。
// q= 段内字段序钉 canonical：值字段 NaN 如实「nan」不虚构 0。
package main

import (
	"fmt"
	"strconv"
	"strings"

	"o/internal/portfolio/allocin"
)

// ainQ 维段格式化——vals 冒号联+末位 quality（canonical 六维
// 字段序逐维钉死见下 ainSeg）。
func ainQ(vals []string, q string) string {
	return strings.Join(append(vals, "q="+q), ":")
}

// ainF 浮点格式化——复用 rcpF 口径（≥1000 定点无指数，小量 'g'4，
// NaN/Inf 如实「nan」）。
func ainF(v float64) string { return rcpF(v) }

// ainSeg 单族卡段——六维全字段机读（key 含冒号不含空格/竖线安全，
// 同 evladder 量表契约形）。
func ainSeg(c allocin.Card) string {
	return fmt.Sprintf("fam=%s act=%d "+
		"net=%s "+
		"risk=%s "+
		"cap=%s "+
		"corr=%s "+
		"liq=%s "+
		"cost=%s",
		c.Key, c.Act,
		ainQ([]string{ainF(c.Net.Mean), c.Net.Unit,
			strconv.Itoa(c.Net.N), ainF(c.Net.DenomUSD)}, c.Net.Quality),
		ainQ([]string{ainF(c.Risk.RUnitUSD), ainF(c.Risk.UnitNotionalUSD),
			c.Risk.ResolveSrc}, c.Risk.Quality),
		ainQ([]string{ainF(c.Cap.USD), c.Cap.Method,
			ainF(c.Cap.Vol24hUSD)}, c.Cap.Quality),
		ainQ([]string{c.Corr.Cluster, ainF(c.Corr.MaxAbsRho),
			strconv.Itoa(c.Corr.PairsN), strconv.Itoa(c.Corr.MemberN)},
			c.Corr.Quality),
		ainQ([]string{ainF(c.Liq.ExitDays), ainF(c.Liq.ExitCostBps),
			c.Liq.Method}, c.Liq.Quality),
		ainQ([]string{ainF(c.Cost.NetUSD), ainF(c.Cost.GrossUSD),
			ainF(c.Cost.CostUSD), c.Cost.Unit,
			strconv.Itoa(c.Cost.WindowDays)}, c.Cost.Quality))
}

// ainFPPart 指纹段——六维 quality+关键读数全入纹（读数变=纹变自报，
// 同 evladder/riskcap 量表惯例）。
func ainFPPart(c allocin.Card) string {
	return fmt.Sprintf("%s|%d|%s|%s|%d|%s|%s|%s|%s|%s|%d|%s|%s|%s|%s",
		c.Key, c.Act,
		c.Net.Quality, c.Net.Unit, c.Net.N,
		c.Risk.Quality, c.Risk.ResolveSrc,
		c.Cap.Quality, c.Cap.Method,
		c.Corr.Quality, c.Corr.PairsN,
		c.Liq.Quality, c.Liq.Method, c.Cost.Quality, c.Cost.Unit)
}

// ainNote 全行文面——v=指纹+nav=头注记（rcpNAV 同源直引，缺席
// nan）+ 族段「 | 」连接。
func ainNote(fp string, navUSD float64, rows []ainRow) string {
	segs := make([]string, 0, len(rows))
	for _, r := range rows {
		segs = append(segs, ainSeg(r.card))
	}
	return fmt.Sprintf("v=%s nav=%s %s", fp, ainF(navUSD),
		strings.Join(segs, " | "))
}
