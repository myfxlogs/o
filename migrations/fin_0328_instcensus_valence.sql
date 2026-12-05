-- depends_on: fin_0325_inflight_burn_key.sql
-- fin_0328_instcensus_valence.sql —— O-60810 venue 新品普查 valence 种键
-- （canonical=docs/designs/venue-inst-census.md——venue 可交易 instrument
--   集×名册/registry 对拍→新品升件；fin_0177 惧值面 esc_key=class∨
--   class/scope，未登记=基线50）：
--     venue_inst_newclass  新资产类新品（venue instCategory=3 权益/
--                          代币化股票族及未识类目）=80——研究席直送档
--                          （dispatch_research 第五触发 vcenclass 日闸
--                          聚合唤起，O-60810 钦定「代币化股票级=研究席
--                          直送」）
--     venue_inst_new       已知类新品（crypto/commodity 常规新上市）
--                          =40——事实帧：高于内务噪音、低于事件档
INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('venue_inst_newclass',80,'venue 新品·新资产类（权益/代币化股票等未识类目）——研究席直送档（O-60810）'),
  ('venue_inst_new',40,'venue 新品·已知类常规上市事实帧（O-60810）')
ON CONFLICT (esc_key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM ops_esc_valence WHERE esc_key IN
--     ('venue_inst_newclass','venue_inst_new');
