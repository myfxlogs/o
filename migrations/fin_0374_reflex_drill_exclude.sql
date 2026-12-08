-- depends_on: fin_0368_position_drift_open.sql
-- fin_0374_reflex_drill_exclude.sql —— O-70710 急诊反射口径修（P0 插单）：
--   「错单撒」弧 trigger_sql 原口径=fin_order_leg failed/ambiguous
--   15min≥5 全量计数——含 lifecycle 演习腿（fin_strategy.
--   template_ref='simdrill%' 系：state=absent 凭据未落的 venue 试探
--   重试，30min 重试波周期性≥5 误触 risk.kill_switch，新开仓全拦；
--   实证升件#84893 误触发/#84923 判复=真单径 SWAP 三 filled 健康）。
--   修=判据只计真单径腿：经 fin_execution.strategy_ref→fin_strategy
--   排 simdrill% 模板族；LEFT JOIN 全链——execution/strategy 缺席
--   （手工/外仓/孤儿腿）template_ref NULL=判不出=默认当真单计
--   （spec 铁界：宁可误报不可漏报失控）。真单腿 failed/ambiguous
--   计数语义零弱化（7d 普查=failed/ambiguous 全为 simdrill 79 行，
--   真单失败样本=0——过滤面精确无附带伤）。
--   trigger_desc 同步口径注记（烙痕行载判据描述=审计面）。
UPDATE fin_reflex_arc
SET trigger_sql = '(SELECT count(*) FROM fin_order_leg l
 LEFT JOIN fin_execution e ON e.id=l.execution_id
 LEFT JOIN fin_strategy s ON s.id=e.strategy_ref
 WHERE l.state IN (''failed'',''ambiguous'') AND l.ts>now()-interval ''15 minutes''
   AND (s.template_ref IS NULL OR s.template_ref NOT LIKE ''simdrill%'')) >= 5',
    trigger_desc = '执行腿 failed/ambiguous 15min≥5=下单径失控撒单（演习腿 simdrill% 模板族除外——O-70710；缺席/判不出腿默认当真单计）',
    note = note || '；O-70710 演习腿过滤（simdrill% 模板族经 execution→strategy 判别，NULL=当真单计）'
WHERE bleed = '错单撒';
