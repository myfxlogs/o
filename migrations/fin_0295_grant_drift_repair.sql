-- 0295 审计/1201-forensic 升件#51560 授权漂移补授——迁移 SELECT 声明对
-- ×实机全谱对拍 125 钉出表级权缺 5 对象面（对象在而授权无=静默读洞，
-- fin_0294 fin_venue_roster×review_rw 同族第四波显形）：
--   fin_0071 fin_host_metrics×collector_rw  SELECT,INSERT,UPDATE 全抹
--   fin_0086 ops_event×research_rw          INSERT 缺（SELECT 独存=
--           ops_seat_latest/ops_ticket_state×research_rw SELECT 缺）
--           +ops_event_id_seq USAGE 缺
--   fin_0088 ops_headless×research_rw       SELECT,INSERT,UPDATE 全抹
--           +ops_headless_seq USAGE 缺
--   fin_0091 ops_ticket_usage×research_rw   SELECT,INSERT 全抹
--           +ops_ticket_usage_id_seq USAGE 缺
-- 疑因=对象迁移后 DROP+CREATE 重建抹 ACL∨声明施于对象缺席窗——
-- 补授照 fin_0103 条件幂等形回 canonical 链（列级 SELECT (cols) 授
-- 三对实查在权不掺）；机检闸=check_bridge_registry ①e 迁移授权
-- 全谱列（GRANTCOV-DYN）防再回潮。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='collector_rw') THEN
        EXECUTE 'GRANT SELECT, INSERT, UPDATE ON fin_host_metrics TO collector_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='research_rw') THEN
        EXECUTE 'GRANT INSERT ON ops_event TO research_rw';
        EXECUTE 'GRANT USAGE ON SEQUENCE ops_event_id_seq TO research_rw';
        EXECUTE 'GRANT SELECT ON ops_event, ops_seat_latest, ops_ticket_state TO research_rw';
        EXECUTE 'GRANT SELECT, INSERT, UPDATE ON ops_headless TO research_rw';
        EXECUTE 'GRANT USAGE ON SEQUENCE ops_headless_seq TO research_rw';
        EXECUTE 'GRANT SELECT, INSERT ON ops_ticket_usage TO research_rw';
        EXECUTE 'GRANT USAGE ON SEQUENCE ops_ticket_usage_id_seq TO research_rw';
    END IF;
END $$;
