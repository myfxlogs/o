-- depends_on: fin_0318_llm_usage_outcome_comment.sql
-- fin_0320_llm_usage_roster_rw_grant.sql —— O-60065 恢复前阻断件根修：
--
--   生产实证（2026-12-03 部署后回验，master 6b51a085a——fin_0316/0317/
--   0318/0319 均已入 schema_migrations）：fin_0316 只授 o_fin_ro SELECT，
--   实际读写角色 roster_rw（FIN_PG_DSN 用户——run.sh export 水印
--   SELECT+INSERT、budget_gate.sh 日计数 SELECT 同径）对 fin_llm_usage
--   零权：has_table_privilege SELECT=f INSERT=f、fin_llm_usage_id_seq
--   USAGE=f SELECT=f；事务内 INSERT ... RETURNING 实测 permission
--   denied rc=3。恢复后果=系统性 fail-closed/失明：水印 SELECT 必败
--   →落 .usage-unreadable 禁 resume；INSERT 必败→升
--   usage_write_failed 预算账永无行；budget_gate 日计数读败→预算闸
--   fail-closed——认知恢复被本件阻断，非 O-59664 写径逻辑错误
--   （O-59664 已正确把写败识破）。
--   修法=补 roster_rw 最小授权三件（fin_0210/fin_0294/fin_0319 同场景
--   先例——链外角色 pg_roles 存在性门防 fresh 测试库炸链，
--   grant-role-missing-freshdb-chain-bomb canon 在案）：
--     ① fin_llm_usage         SELECT+INSERT（run.sh 落行+水印读——
--        RETURNING id 需 SELECT 谓词同授）
--     ② fin_llm_usage_id_seq  USAGE+SELECT（bigserial nextval/currval）
--   角色分工：roster_rw=run.sh/budget_gate.sh 实际读写角色；
--   o_fin_ro=只读审计角色（fin_0316 已授 SELECT 不动）。不放宽
--   UPDATE/DELETE——用量账 append-only 语义，行不改不删。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT, INSERT ON fin_llm_usage TO roster_rw';
        EXECUTE 'GRANT USAGE, SELECT ON SEQUENCE fin_llm_usage_id_seq TO roster_rw';
    END IF;
END $$;

-- 回滚备案（手工——迁移链不回滚惯例，此段=应急备案）：
--   REVOKE SELECT, INSERT ON fin_llm_usage FROM roster_rw;
--   REVOKE USAGE, SELECT ON SEQUENCE fin_llm_usage_id_seq FROM roster_rw;
