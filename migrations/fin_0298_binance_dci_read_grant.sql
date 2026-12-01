-- fin_0298 O-52057 复产取证补授——binance DCI avail 读面 review_rw 漏权根修。
-- 生产实证（2026-12-01 OCI o-research/FIN_PG_DSN=review_rw）：
--   SELECT fin_partner_payable → permission denied → binanceCoins err →
--   545 件 bnd-dci 全列 unevaluable/coins_absent；
--   md_account_events 同漏权——binanceStreamSpot 鲜值读面设计成径却恒回落 REST。
-- 病灶谱=grant-not-in-migration-silent-dead：表/消费面出生迁移未把消费角色
-- GRANT 写回 canonical 链。本迁补声明后，check_bridge_registry 迁移授权列
-- 对漂移/抹权有机检咬合面；权限最小=SELECT 只读，不写。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
		EXECUTE 'GRANT SELECT ON fin_partner_payable TO review_rw';
		EXECUTE 'GRANT SELECT ON md_account_events TO review_rw';
	END IF;
END $$;
