// selfstate_inflow.go —— O-100020 入流衰减量表段（业主令派单
// #104640 积压根抽③——判词锚「入流曲线=智商曲线」：同族入流衰减=
// 学会，不衰减=没学会；业主可视=self_state 既有呈现面延伸）。
//
// 数据面=既有行族键聚合零新采集：
//   - esc 面：ops_event event='升件'，族键=esc_class@esc_scope
//     （与 escClusterSeg/O-100018 簇化族键同源——立法复用禁散点）；
//   - econ lesson 面：fin_econ_lesson，族键=kind|reason
//     （reason=numbers->>'reason' 死因族——与 deadSignature 同分组口径）；
//   - eng lesson 面：fin_eng_lesson，族键=signature
//     （矿工聚类签名本体——fin_0120 钦定「signature=聚类签名」
//     升件=esc_class+esc_scope／驳回族=票号维度键，与 O-100018
//     族键定义同一机读源，禁另立键）。
//
// 周环比=滚动 7d 当周 vs 前 7d：衰减率=(前−当)/前×100，正=衰减
// （学会），负/零=未衰减；前周零基当周有量=「新生」如实标。
// 值入帧不入纹——率值漂移不构结构变（同 cluster/econ 段律）。
package main

import (
	"context"
	"fmt"
	"strings"
)

// inflowTopN 入流段族数截断（self_state 帧面预算——top5 族够业主
// 一眼读全，超出族并入「…+N」计数不逐族列）。
const inflowTopN = 5

// inflowDecayRow 一族周环比载（key=族键显示形,cur/prev=当/前周入流量）。
type inflowDecayRow struct {
	key  string
	cur  int
	prev int
}

// inflowSeg 入流衰减段——两面各取 topN 后合排输出「key:cur/prev→±pct」。
// 读败=「读败」不炸帧（账页面读败如实呈同段律）；零行=「0」。
func (c coreService) inflowSeg(ctx context.Context) string {
	rows := map[string]*inflowDecayRow{}
	escRows, err := c.pool.Query(ctx, `SELECT esc_class||'@'||esc_scope AS k,
		count(*) FILTER (WHERE ts>now()-interval '7 days') AS cur,
		count(*) FILTER (WHERE ts<=now()-interval '7 days') AS prev
		FROM ops_event
		WHERE event='升件' AND ts>now()-interval '14 days'
		  AND esc_class IS NOT NULL AND esc_class<>''
		  AND esc_scope IS NOT NULL AND esc_scope<>''
		GROUP BY 1`)
	if err != nil {
		return "读败"
	}
	for escRows.Next() {
		var k string
		var cur, prev int
		if escRows.Scan(&k, &cur, &prev) == nil {
			rows["e:"+k] = &inflowDecayRow{key: k, cur: cur, prev: prev}
		}
	}
	if err := escRows.Err(); err != nil {
		escRows.Close()
		return "读败"
	}
	escRows.Close()
	lesRows, lerr := c.pool.Query(ctx, `SELECT kind||'|'||COALESCE(numbers->>'reason','-') AS k,
		count(*) FILTER (WHERE ts>now()-interval '7 days') AS cur,
		count(*) FILTER (WHERE ts<=now()-interval '7 days') AS prev
		FROM fin_econ_lesson
		WHERE ts>now()-interval '14 days'
		GROUP BY 1`)
	if lerr != nil {
		return "读败"
	}
	for lesRows.Next() {
		var k string
		var cur, prev int
		if lesRows.Scan(&k, &cur, &prev) == nil {
			rows["l:"+k] = &inflowDecayRow{key: "lesson:" + k, cur: cur, prev: prev}
		}
	}
	if err := lesRows.Err(); err != nil {
		lesRows.Close()
		return "读败"
	}
	lesRows.Close()
	engRows, gerr := c.pool.Query(ctx, `SELECT signature AS k,
		count(*) FILTER (WHERE ts>now()-interval '7 days') AS cur,
		count(*) FILTER (WHERE ts<=now()-interval '7 days') AS prev
		FROM fin_eng_lesson
		WHERE ts>now()-interval '14 days' AND signature<>''
		GROUP BY 1`)
	if gerr != nil {
		return "读败"
	}
	for engRows.Next() {
		var k string
		var cur, prev int
		if engRows.Scan(&k, &cur, &prev) == nil {
			rows["g:"+k] = &inflowDecayRow{key: "eng:" + k, cur: cur, prev: prev}
		}
	}
	if err := engRows.Err(); err != nil {
		engRows.Close()
		return "读败"
	}
	engRows.Close()
	return inflowDecayText(rows)
}

// inflowDecayText 聚合段文纯件——按 cur+prev 量降序取 topN，逐族
// 「key:cur/prev→±pct」；prev=0∧cur>0=「新生」，双零剔（无信息族）。
func inflowDecayText(rows map[string]*inflowDecayRow) string {
	var list []*inflowDecayRow
	for _, r := range rows {
		if r.cur+r.prev > 0 {
			list = append(list, r)
		}
	}
	if len(list) == 0 {
		return "0"
	}
	// 量降序排（cur+prev——衰减判读面=族体量序，非衰减率序）。
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if list[j].cur+list[j].prev > list[i].cur+list[i].prev {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
	shown := list
	more := 0
	if len(shown) > inflowTopN {
		more = len(shown) - inflowTopN
		shown = shown[:inflowTopN]
	}
	parts := make([]string, 0, len(shown))
	for _, r := range shown {
		var decay string
		switch {
		case r.prev == 0:
			decay = "新生"
		case r.cur == 0:
			decay = "绝迹"
		default:
			pct := float64(r.prev-r.cur) / float64(r.prev) * 100
			decay = fmt.Sprintf("%+.0f%%", pct)
		}
		s := fmt.Sprintf("%s:%d/%d→%s", r.key, r.cur, r.prev, decay)
		if len(s) > 60 {
			s = s[:57] + "…"
		}
		parts = append(parts, s)
	}
	out := strings.Join(parts, "|")
	if more > 0 {
		out += fmt.Sprintf("|…+%d族", more)
	}
	return out
}
