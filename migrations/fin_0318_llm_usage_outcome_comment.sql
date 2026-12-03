-- depends_on: fin_0317_wake_economics.sql
-- fin_0318_llm_usage_outcome_comment.sql —— O-59664 件⑤口径修补：
--
--   fin_0317 已在生产部署（outcome 列在案）；其列注释仍写旧口径
--   「窗内 act 行计数机械判」——O-59241 复审返修后真源已改=同 unit
--   唤知收口行 outcome=<词> 显式机读词面（runbook 契必填字段），
--   禁窗内全系统跨席计数。只改 COMMENT 不动旧迁移已执行事实。

COMMENT ON COLUMN fin_llm_usage.outcome IS
    'O-59241 收口 outcome∈{action,noop,blocked,unknown}——同 unit 唤知收口行 outcome=<词> 显式机读词面(runbook 契必填);缺证/亡场=unknown 不虚构;禁窗内跨席计数(O-59664 口径修补)';

-- 回滚备案（手工）：
--   COMMENT ON COLUMN fin_llm_usage.outcome IS
--     'O-59241 收口 outcome∈{action,noop,blocked,unknown}——窗内 act 行计数机械判,无法判=unknown 不虚构';
