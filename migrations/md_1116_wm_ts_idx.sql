-- 1116 水印列 ts 索引（工单O-51979——check_bridge_registry 水印列
-- max(ts) 对 fin_opp_eval(≈813MB/87.9万行)/md_signal 全表扫放大面根修：
-- btree(ts) 使 max(ts) 走索引倒扫 O(log n) 替 O(N) seq scan）。
-- 桥表同形=fin_0297 同文镜像（DDL 归一化断言钉——两链语句全等）。
-- 取舍记录：首选 btree ts 索引最小侵入径；CREATE INDEX 普通型——迁移
-- 单事务径（pgstore.Migrate tx.Exec 全文件一事务）禁 CONCURRENTLY；
-- fin_opp_eval <百万行构建秒级、SHARE 锁写阻塞在部署窗一次性成本可受，
-- 备选「id 倒序取 ts」对 md_signal 无单调列不可用、对 fin_opp_eval
-- now() 事务时序≠id 序非严格等价——索引径语义最净。
CREATE INDEX IF NOT EXISTS fin_opp_eval_ts ON fin_opp_eval(ts);
CREATE INDEX IF NOT EXISTS md_signal_ts ON md_signal(ts);
