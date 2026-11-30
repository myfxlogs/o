-- fin_0291 派发超时哨阈键（工单O-48093——合并侧landq_starved有哨、派发侧
-- 裸奔实证#47444 静默3h+；hungerTick 同槽探针族阈值热启键）：
--   0290 已让位 O-49818 binance_dci（schema_migrations version PK 撞号
--   预防性让号）；P2>2h/P3>6h 钦定值种子；dispatchable 集=ops_ticket_desk
--   视图谓词（workable∧证=∧rank≤wip_limit）零新表。热改走 app_config
--   UPDATE，无部署窗。
INSERT INTO app_config(key,value) VALUES
 ('dm.hunger.dispstarve_p2_hours','2'),
 ('dm.hunger.dispstarve_p3_hours','6')
ON CONFLICT (key) DO NOTHING;
