-- fin_0356 复审机落账——ops_event_sem_matrix 补「唤起×复审机」放行组合。
-- 背景（O-70370 复审器官首 firing 实证 2026-12-07）：dispatch_review.sh
-- 单飞锁 INSERT seat='复审机' event='唤起' 被 ops_event_sem_gate loud 拒
-- ——矩阵在册事件×未登记 seat=物理拒（闸做对了：新 seat 入册本就该显式，
-- fin_0187 施工机/fin_0211 研究机同型先例）。复审机其余写面皆闸外词
-- 直通不涉——唤起果/唤起败/唤起拒/量表(budget_admit|block)/会话收口/
-- 复审过/处置×复审席(在册)/裁决×复审席(在册)——白名单收紧面不松。
-- 锁键语义同构：7974=复审机跨机单飞锁（唤知7969/施工7972/研究7973
-- 之后分域同座不同账）。
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('唤起','复审机','','复审机触发拍唤起锁 seat 分账——工单O-70370 复审器官立案（dispatch_review.sh 候审集驱动→systemd-run 单飞唤复审席会话；锁键 7974 与 7969/7970/7971/7972/7973 分域同构语义同座不同账）')
ON CONFLICT (event,seat) DO NOTHING;
