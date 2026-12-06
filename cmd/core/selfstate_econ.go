// selfstate_econ.go —— 自态账升件经济闭环段（O-69200 件④——
// 24h 处置率/复火率/待决队列深度）。从 selfstate_beat.go 拆出
// ——棘轮基线 >300 行只许缩不许长。
package main

import (
	"context"
	"fmt"
)

// escEconSeg 升件经济闭环段（O-69200 件④）——24h 窗三率：
// 处置率=(总-未决)/总（未决判据=seg② 同式升件#id 引证）、
// 复火率=1-distinct(class,scope)/总（同对象复火占比）、
// 队列深度=ops_esc_pending 行数（spec 队≤20 验收面）。读败=读败
// 不炸帧（段标 ?）；零升件=如实 0 件档。
func (c coreService) escEconSeg(ctx context.Context) string {
	var tot, unres, dist int
	if err := c.pool.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE NOT EXISTS (
			SELECT 1 FROM ops_event x WHERE x.ts>e.ts
			AND (x.note ~ ('升件#'||e.id::text||'([^0-9]|$)')
			 OR EXISTS (SELECT 1 FROM regexp_matches(x.note,'升件#(\d+)-(\d+)','g') AS m(mm)
			   WHERE e.id BETWEEN mm[1]::bigint AND mm[2]::bigint)))),
		count(DISTINCT (esc_class, esc_scope))
		FROM ops_event e WHERE e.event='升件' AND e.ts>now()-interval '24 hours'`).
		Scan(&tot, &unres, &dist); err != nil {
		return "?"
	}
	var q int
	if err := c.pool.QueryRow(ctx, `SELECT count(*) FROM ops_esc_pending`).Scan(&q); err != nil {
		q = -1
	}
	if tot == 0 {
		return fmt.Sprintf("24h:0件 队:%d", q)
	}
	disp := 100 * (tot - unres) / tot
	refire := 100 * (tot - dist) / tot
	return fmt.Sprintf("24h:%d件 处置:%d%% 复火:%d%% 队:%d", tot, disp, refire, q)
}
