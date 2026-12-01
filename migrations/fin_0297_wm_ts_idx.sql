-- 0297 水印列 ts 索引（工单O-51979——check_bridge_registry 水印列
-- max(ts) 全表扫放大面根修；桥表同形=md_1116 同文镜像，DDL 归一化
-- 断言钉两链语句全等）。fin_eval_reject=fin 域单链表（fin_0068/fin_0084
-- arch 对）只此链落索引。取舍同 md_1116 注：普通 CREATE INDEX（迁移
-- 单事务禁 CONCURRENTLY），表量级构建秒级 SHARE 锁部署窗可受。
CREATE INDEX IF NOT EXISTS fin_opp_eval_ts ON fin_opp_eval(ts);
CREATE INDEX IF NOT EXISTS md_signal_ts ON md_signal(ts);
CREATE INDEX IF NOT EXISTS fin_eval_reject_ts ON fin_eval_reject(ts);
