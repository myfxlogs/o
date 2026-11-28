package guard

// 仓域收窄件（坑处置根修——simdrill 演习仓行混入 fin_position 全表扫域,
// 生产 warden 幻影触发真平轧死活仓实证;双向隔离:生产域滤演习仓,
// 专仓哨戒只照护己 strategy,账户级全局扫归生产域独占）。

import "fmt"

// OnlyStrategy 仓域收窄到单 strategy 行（simdrill 等专仓哨戒件——演习
// warden 只照护己仓,全表他仓不可见;且 dd/dir/emergency 全局扫在本域
// 跳过=账户级闸归生产哨戒独占）。
func (w *Warden) OnlyStrategy(id int64) { w.onlyStrat = id }

// posScope 仓域谓词片段（joinedStrat=查询已 LEFT JOIN fin_strategy s 时用
// 直列式,否则走 NOT IN 子查询——两式同语义双形,件内字段注入无外部参）。
func (w *Warden) posScope(joinedStrat bool) string {
	if w.onlyStrat > 0 {
		return fmt.Sprintf("AND p.strategy_ref = %d", w.onlyStrat)
	}
	if joinedStrat {
		return `AND COALESCE(s.template_ref,'') NOT LIKE 'simdrill%'`
	}
	return `AND p.strategy_ref NOT IN (SELECT id FROM fin_strategy WHERE template_ref LIKE 'simdrill%')`
}
