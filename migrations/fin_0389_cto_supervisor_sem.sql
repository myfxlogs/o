-- depends_on: fin_0154_ops_event_sem_gate.sql
-- fin_0389_cto_supervisor_sem.sql —— CTO supervisor 落账——
-- ops_event_sem_matrix 补「唤起×CTO机」（工单O-99770）。
-- 「唤起」=闸内词（矩阵在册），新 seat 未经入册=gate loud 拒写
-- （fin_0211 研究机同型先例——闸做对了，本件补册非松闸）。
-- 放行组合：cto_supervisor.sh goal re-arm 唤起锁 seat 分账——
--   唤知机7969/审计机7970/自我机7971/施工机7972/研究机7973 在案,
--   CTO机=监督拍自审计分账（无跨机单飞锁需求——判定件幂等自闸,
--   seat 分账只为唤起/冷却/预算回读不与他道混账）。
-- CTO机其余写面（唤起跳/唤起败/量表/记事）皆闸外词直通不涉。
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('唤起','CTO机','','CTO supervisor goal re-arm——工单O-99770 事件驱+goal有界化（intake/票链/cos_scan未决三触发面,空闲闸+同root冷却+24h预算fail-closed;判定件=tools/opstool/cto_supervisor.sh,踹径=o-cto-dispatch.service+wakebus顺带踹）')
ON CONFLICT (event,seat) DO NOTHING;
