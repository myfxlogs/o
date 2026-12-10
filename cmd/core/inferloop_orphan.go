package main

// inferloop_orphan.go —— O-99900 lesson 域升件孤儿闸（从
// inferloop.go 拆出过 check-lines 棘轮——消费环本体+孤儿
// 对账各自成件）。

import (
	"context"
	"fmt"
	"log"
)

// lessonEscOrphanSweep 非 pending 教训的 lesson 域升件孤儿闸
// （O-99900——#79072 实证：lesson 翻 verdicted/canon 后本环只扫
// pending，其 learn_canon/learn_stale scope 开态升件无机械闭环
// 者——#68047/#68163 靠处置席手销判词「假于当前」在案）。扫
// status<>'pending' 且无同签名 pending 行的 lesson，其
// learn_canon/learn_stale scope 存在未销升件→落恢复行引
// 升件#id 自闭（同 recoverNote 引证形——未销判据=后文无
// 升件# 引证，窗口不限龄）。只闭升件账不动 lesson 终态——
// spec④ 边界：未核验教训不机械翻绿，本件只认「底层命题已出
// pending」机械事实，语义判词仍归会话。
func (c coreService) lessonEscOrphanSweep(ctx context.Context) {
	rows, err := c.pool.Query(ctx, `SELECT e.id, e.esc_class, l.id, l.status, l.signature
		FROM ops_event e
		JOIN fin_eng_lesson l
		  ON e.esc_scope='lesson:'||l.signature
		 AND l.status<>'pending'
		 AND NOT EXISTS (SELECT 1 FROM fin_eng_lesson lp
			WHERE lp.status='pending' AND lp.signature=l.signature)
		WHERE e.event IN ('升件','候票','观测')
		  AND e.esc_class IN ('learn_canon','learn_stale')
		  AND e.ts>now()-interval '400 days'
		  AND NOT EXISTS (SELECT 1 FROM ops_event x WHERE x.ts>e.ts
			AND x.note LIKE '%升件#%'
			AND (x.note ~ ('升件#'||e.id::text||'([^0-9]|$)')
				OR EXISTS (SELECT 1 FROM regexp_matches(x.note,'升件#(\d+)-(\d+)','g') AS m(mm)
					WHERE e.id BETWEEN mm[1]::bigint AND mm[2]::bigint)))
		ORDER BY e.id`)
	if err != nil {
		return // 读件败本拍让位（全谱同律）
	}
	type orphan struct {
		escID     int64
		class     string
		lessonID  int64
		status    string
		signature string
	}
	var hits []orphan
	seen := map[int64]bool{} // 同签名多 lesson 行并存时 JOIN 放大——按 escID 去重防恢复行重发
	for rows.Next() {
		var h orphan
		if rows.Scan(&h.escID, &h.class, &h.lessonID, &h.status, &h.signature) == nil && !seen[h.escID] {
			seen[h.escID] = true
			hits = append(hits, h)
		}
	}
	rows.Close()
	for _, h := range hits {
		if _, err := c.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES('探测席','恢复','',$1)`,
			fmt.Sprintf("升件#%d 复绿——%s/lesson:%s 底层命题已终态（lesson#%d status=%s）——lesson 出 pending 后签名簇不再评，孤儿升件机械自闭（O-99900）",
				h.escID, h.class, h.signature, h.lessonID, h.status)); err != nil {
			log.Printf("[inferloop] 孤儿升件自闭写败 esc#%d: %v", h.escID, err)
		}
	}
}
