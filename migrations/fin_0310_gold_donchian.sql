-- fin_0310: O-54600 GOLD# Donchian60/20 paper 探针族播种（O-54599 普查
--   rank1 交付件③）——research.goldtr.* 判据键+fin_opp_template 注册行。
--   迁移只种键禁 UPDATE 既有值（ON CONFLICT DO NOTHING——同 fin_0301 例）。
INSERT INTO app_config(key,value) VALUES
  ('research.goldtr.scan_interval_min','240'),
  ('research.goldtr.entry_lookback','60'),
  ('research.goldtr.exit_lookback','20'),
  ('research.goldtr.replay_days','120'),
  ('research.goldtr.winrate_lb','0.25'),
  ('research.goldtr.min_signal_samples','3'),
  ('research.goldtr.hold_days','30'),
  ('research.goldtr.friction_rt','0.001'),
  ('research.goldtr.min_net_apr','0.05'),
  ('research.goldtr.symbols','["GOLD#"]')
ON CONFLICT (key) DO NOTHING;
-- fin_opp_template 注册行归 md 链 md_1118（fin_0234 钦定：fin_opp_template
--   正本归 PG-md，fin 侧为镜像只读副本——两链对拍闸在案）。
