-- 0282 条件请求榜落榜件 seat 入册（O-46775——孤儿坑根修）：
-- condreq.Request/RequestTx 新 pending 行同事务落
-- ops_event event='条件请求' 榜行（Act 条件请求榜只读该事件类——
-- fin_condition_gap 请托不上榜=升件引证销后无入口可点「已办」实证：
-- 升件#46278 处置后 gap#1519 仍 pending 成孤儿）。
-- seat='condreq'=请求盒写者身份（平台层统一出口——调用臂经
-- note 内 fin_condition_gap#<id>/kind/venue/surface 溯源，
-- 不为每臂各开 seat）。
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('条件请求','condreq','','O-46775 请求盒落榜件——condreq.Request 新 pending 行同事务写 Act 条件请求榜行（请托上榜=孤儿坑根修）；seat=请求盒写者身份非调用臂（臂溯源=note 引 fin_condition_gap#id）')
ON CONFLICT (event,seat) DO NOTHING;
