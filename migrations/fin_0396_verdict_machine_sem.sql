-- fin_0396 裁定机落账——ops_event_sem_matrix 补「唤起×裁定机」放行组合。
-- 背景（O-100009 验尸裁定链机械唤起根修）：fin_econ_lesson pending 积压
-- 22 件/最老 69h+ 零裁定——唤知/施工 dispatch 除编（fe7615467）后触发面
-- 真空，本票新建 dispatch_verdict.sh→systemd-run 唤裁定席会话。
-- 裁定机其余写面皆闸外词直通不涉——唤起果/唤起败/唤起拒/量表
-- (budget_admit|block)/会话收口——白名单收紧面不松（fin_0356 复审机同型先例）。
-- 锁键语义同构：7975=裁定机跨机单飞锁（唤知7969/审计7970/自我7971/
-- 施工7972/研究7973/复审7974 之后分域同座不同账）。
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('唤起','裁定机','','裁定机触发拍唤起锁 seat 分账——工单O-100009 验尸裁定链唤起根修（dispatch_verdict.sh fin_econ_lesson pending 阈驱动→systemd-run 单飞唤裁定席会话；锁键 7975 与 7969/7970/7971/7972/7973/7974 分域同构语义同座不同账）')
ON CONFLICT (event,seat) DO NOTHING;
