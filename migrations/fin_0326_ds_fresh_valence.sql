-- depends_on: fin_0325_inflight_burn_key.sql
-- fin_0326_ds_fresh_valence.sql —— O-60910 数据集鲜度普查 valence 种键
-- （fin_0177 惧值面 esc_key=class∨class/scope，未登记=基线50；
--   单元死=产单元心跳死因第二类——断流75 同族感知失能档，
--   略低于断流面因它是因层票非果层票）：
--     单元死  70（产单元 roster 心跳陈>5min 且支撑数据集断流在案——
--             心跳面缺/不可考不归此类，hbm/nob 因载断流票 note）
INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('单元死',70,'产单元心跳死=采集链断因层票（O-60910 数据集鲜度普查双因分立）')
ON CONFLICT (esc_key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM ops_esc_valence WHERE esc_key='单元死';
