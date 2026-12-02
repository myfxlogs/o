-- fin_0308 eval 脉冲桥补扫描活性列（工单O-54603）：md_eval_pulse
-- （fin_0148 T-0485 bridge 表）增 last_scan_ts——projector 自 md 正本
-- md_eval_beat（md_1117）聚合桥写。两列分读：last_scan_ts=臂扫描
-- 活性（enabled 超龄闸判据）、last_eval_ts=版本史插入新鲜度
-- （产出语义不动）。存量行 NULL=臂未接脉搏面（部署前/未走
-- evalgate 径）——闸侧 NULL 回退 last_eval_ts 保守阈。
ALTER TABLE md_eval_pulse ADD COLUMN IF NOT EXISTS last_scan_ts timestamptz;
COMMENT ON COLUMN md_eval_pulse.last_scan_ts IS
  '臂扫描活性脉搏（O-54603 md_eval_beat 桥）——enabled 模板超龄闸判据；NULL=未接脉搏面回退 last_eval_ts';
