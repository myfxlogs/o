// registry.go —— dcd 枚举面/模板启用集注册表读件（run.go 拆分——
// 300 行棘轮；语义零改纯搬迁）。
package dcd

import (
	"context"
)

// surfaces 枚举面读表（注册表×模板适用声明 join——「注册+声明=探员即枚举」
// 扩张机制唯一真源；关态面随全集返出——扩张自证断言面，scan 只取 enabled）。
// O-33377：声明闸不挂 t.enabled——产品册=venue 真相目录非策略产出，模板
// 禁用不该弄瞎传感器（287249 案禁因复核恰需新鲜目录证伪；提案闸在下游
// 模板合格判据另闸，目录新鲜≠放行）。面级 kill-switch=cs.enabled 照旧。
func (r *Runner) surfaces(ctx context.Context) ([]Surface, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT cs.venue,cs.surface,cs.endpoint_family,
		cs.product_family,cs.enabled
		FROM fin_capability_surface cs
		JOIN fin_opp_template t ON t.venue=cs.venue AND t.surface=cs.surface
		WHERE cs.rw_class='read' AND t.template IN ('dcd_call','dcd_put')
		ORDER BY 1,2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Surface
	for rows.Next() {
		var s Surface
		if err := rows.Scan(&s.Venue, &s.Surface, &s.EndpointFamily, &s.ProductFamily, &s.Enabled); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// enabledTemplates 面级模板启用集（venue×surface×template 三键——禁用
// 模板评估照跑、提案闸在 persistEval；读败上抛 fail-closed）。
func (r *Runner) enabledTemplates(ctx context.Context, s Surface) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT template FROM fin_opp_template
		WHERE venue=$1 AND surface=$2 AND enabled`, s.Venue, s.Surface)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out[t] = true
	}
	return out, rows.Err()
}
