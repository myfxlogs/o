-- fin_0395 O-100008 fin_opp_hypothesis SG 投影断流根修——projector_rw
-- 补 SELECT on fin_hypothesis_recall_mark（最小授权，只读禁写）。
--
-- 病灶实证（spec 复核成立）：OCI o-projector 日志持续刷
--   hypothesis 回访标记消费: ERROR: permission denied for table
--   fin_hypothesis_recall_mark (SQLSTATE 42501)
-- projectGhostTables() 先 applyHypothesisRecallMarks() 读 SG 标记表，
-- 该步败即 return——后续 fin_opp_hypothesis/fin_opp_template upsert
-- 永不执行：PG-md 正本 max(id)=642461 在册而 SG 镜像 max(id)=641758，
-- 642272/642282/642460/642461 四卡断流。fin_0314 建表时只授 o_fin_ro
-- SELECT 漏 projector_rw——grant-not-in-migration-silent-dead 同族
-- 第七犯（「授给了看得见的角色漏了干活的角色」第三面：写方角色
-- projector_rw 在册却无权读自己消费的标记面）。
-- 同路径逐项取证：fin_opp_hypothesis/fin_opp_template projector_rw
-- SELECT,INSERT,UPDATE,DELETE 已由 fin_0099 在案不重复授；md 正本侧
-- UPDATE 走 MD_PG_DSN=o 属主径无授权债。故本迁移仅补一表一权。
-- 角色缺=DO 门跳过不炸 fresh 测试链（fin_0394 同式）。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='projector_rw') THEN
		EXECUTE 'GRANT SELECT ON fin_hypothesis_recall_mark TO projector_rw';
	END IF;
END $$;

-- 回滚段（手工——迁移链不回滚惯例，此段=应急备案）：
--   REVOKE SELECT ON fin_hypothesis_recall_mark FROM projector_rw;
