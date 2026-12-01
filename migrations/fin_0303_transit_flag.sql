-- fin_0303_transit_flag.sql —— 工单#53707 在途镜像重修：fin_cashflow 加
--   transit 柱（簿记语义=在途证据覆盖镜腿——acct_transfer 守恒配对腿 false、
--   在途预算核销腿 true；迁移时刻既存行全 false=历史无在途镜腿语义，零回填
--   歧义）。transit_stuck/预算核销消费面按 source_table='md_account_events'
--   AND transit=true 精确取（spec③禁混 fin_venue_bill 单边账——
--   md_account_events 帧锚腿族钦定）。
-- 复审#53816①对齐：事故数据矫正已产线落账（fin_cashflow#11783 锚
--   ops_event#53719）——矫正**不随 schema 迁移重放**（部署即二次反销实证），
--   本迁移零数据 insert 纯 DDL。
ALTER TABLE fin_cashflow ADD COLUMN IF NOT EXISTS transit boolean NOT NULL DEFAULT false;
