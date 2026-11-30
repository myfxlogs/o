-- fin_0294 roster 读面补授 review_rw（坑处置:漏授实证——
--   binance DCI 面 binanceClientFor 读 fin_venue_roster 取 cred_ns,
--   OCI o-research FIN 连接角色=review_rw,permission denied→凭据缺席
--   fail-closed,目录读件/评估卡全线哑[生产实勘 WARN 在案];
--   fin_0249 授 roster_rw+o_fin_ro 三角漏 review_rw——研究域=
--   读面消费方,roster=venue 寻址键面,binanceClientFor cmd/core
--   同径窄面复用对称补授同角色）。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
		EXECUTE 'GRANT SELECT ON fin_venue_roster TO review_rw';
	END IF;
END $$;
