-- depends_on: fin_0317_wake_economics.sql
-- fin_0319_statecard_armed_read.sql —— O-59753 件①授权面：
--
--   生产实证（2026-12-03 部署后干跑）：statecard.sh 的 FIN_PG_DSN=
--   roster_rw（派发拍会话角色）对 fin_cmc_write_intent/fin_cmc_write_state
--   无 SELECT——armed 段读败被 q() 吞错假显「无」，而 SG 实查
--   trxtrigger-handoff-b1 armed 36500@0.3 在场。
--   修法=补 roster_rw 最小 SELECT——fin_0210 同场景先例
--   （roster_rw 补 fin_venue_candidate 唤起径读面,只读窄权）。
--   不改走 o_fin_ro 双 DSN 的理由:o_fin_ro 对 ops_ticket_desk 无 SELECT
--   (实证 f)——换 DSN 会拆卡为两凭据源,且 statecard 六段里五段本属
--   roster_rw 读面;扩 roster_rw 窄权与既有授权口径一致。
--   pg_roles 存在性门——fresh 测试库零此角色不炸链
--   (grant-role-missing-freshdb-chain-bomb canon 在案,断言⑧机检)。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_cmc_write_intent TO roster_rw';
        EXECUTE 'GRANT SELECT ON fin_cmc_write_state TO roster_rw';
    END IF;
END $$;

-- 回滚备案（手工）：
--   REVOKE SELECT ON fin_cmc_write_intent FROM roster_rw;
--   REVOKE SELECT ON fin_cmc_write_state FROM roster_rw;
