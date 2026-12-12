-- fin_0405 margin-short 借币证据消费授权（升件#98482 伴生根——审计只证
--   跨池失明，实库对拍补证 review_rw/roster_rw/research_rw/o_fin_ro 全零
--   SELECT）：o-research funding.Runner 经 FIN_PG_DSN=review_rw 读
--   md_margin_borrow；表 fin_0261 建表未授任何应用角色，跨池接对后仍
--   permission denied。授权=review_rw 最小 SELECT（消费面只读；采集写面
--   归 o-core owner/既有写径，不随本件扩写）。
-- depends_on: fin_0261_margin_borrow.sql
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
		EXECUTE 'GRANT SELECT ON md_margin_borrow TO review_rw';
	END IF;
END $$;
