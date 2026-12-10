-- fin_0394 O-99998 qtywatch 消费面 review_rw 最小 SELECT 补授——
-- 授权/扫描失明根修（生产实证：2026-12-08 起 OCI o-research
-- FIN_PG_DSN=review_rw 逐拍 ReconSets 读败
--   ERROR: permission denied for table fin_risk_decision (SQLSTATE 42501)，
--   roster heartbeat 只证进程活=观测盲区两日）。
-- 病灶谱=grant-not-in-migration-silent-dead 同族再犯新变体：
-- fin_0170 只授 roster_rw/o_fin_ro（reconview 消费面），而 qtywatch
-- 臂 recon 链经 FIN_PG_DSN=review_rw 消费同五表零权——「授给了
-- 看得见的角色漏了干活的角色」第二面（fin_0316 判例同型）。
-- 依赖面=代码实读+生产 information_schema.role_table_grants 实查
-- 双证钉死最小五表：fin_account/fin_order_leg/fin_risk_decision/
-- fin_known_residual/fin_transit_hold；fin_position/fin_cashflow/
-- ops_event/ops_event_act 已有权不重复授；app_config 属 escpost
-- EscGate fail-open 容忍读面（读败=闸不启用）——授予将全域激活
-- 复火冷却/日预算经济闸=越本票最小面不授。
-- 只授 SELECT——观测臂纯读面零写权；角色缺=DO 门跳过不炸 fresh
-- 测试链（grant-role-missing-freshdb-chain-bomb canon 同式）。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
		EXECUTE 'GRANT SELECT ON fin_account TO review_rw';
		EXECUTE 'GRANT SELECT ON fin_order_leg TO review_rw';
		EXECUTE 'GRANT SELECT ON fin_risk_decision TO review_rw';
		EXECUTE 'GRANT SELECT ON fin_known_residual TO review_rw';
		EXECUTE 'GRANT SELECT ON fin_transit_hold TO review_rw';
	END IF;
END $$;
