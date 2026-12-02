-- md_1117 eval 扫描活性脉搏（工单O-54603——17:15 集体「死亡」误报根修
-- 前置面）：fin_opp_eval 写径指纹闸（#22904 SameFingerprint）下同
-- (inst,template,direction) 判词+net_apr 未迁不产新版行——1D 棒 roll
-- 间输入全同→last_eval 类新鲜度合法冻结 ~24h，健康臂被读成死臂
-- （md_eval_pulse.last_eval_ts=版本史插入新鲜度≠扫描活性，生产实证
-- dir_perp_mom 冻结 12h+ 而 journal 拍摘要持续在产）。
-- 本表=臂级「我还在评估」心跳面：evalgate.SameFingerprint 单点闸
-- （全族 13 写面唯一汇聚点）节流上报 per-template 扫描脉搏；
-- projector 顺带聚合桥 SG md_eval_pulse.last_scan_ts——活性判据
-- 唯一新鲜度源（last_eval_ts 版本语义不动，两列分读：scan=活、
-- eval=产）。行数=template 数有界（PK upsert 刷新非追加积累）。
CREATE TABLE IF NOT EXISTS md_eval_beat (
    template     text        NOT NULL PRIMARY KEY,
    last_scan_ts timestamptz NOT NULL,
    beat_n       bigint      NOT NULL DEFAULT 0,
    updated_at   timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE md_eval_beat IS
  'eval 扫描活性脉搏（O-54603）——evalgate 单点闸节流上报 per-template；last_scan_ts=臂最近一次进入评估写径时刻（活性判据），与 fin_opp_eval 版本史插入新鲜度正交';
COMMENT ON COLUMN md_eval_beat.last_scan_ts IS '该 template 最近一次 SameFingerprint 调用时刻——臂活性真信号（卡量>0 的拍必经此径）';
COMMENT ON COLUMN md_eval_beat.beat_n IS '累计脉搏数——节流窗内上报次数（诊断面：beat_n 增量=活跃度）';
