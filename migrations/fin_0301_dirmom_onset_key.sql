-- fin_0301: O-52777 单次入场律判据键播种——research.dirmom.onset_max_age_bars
--   缺省 1（信号期只在初现棒起提案;键缺/读败按 1——迁移只种键禁 UPDATE 既有值）。
INSERT INTO app_config(key,value) VALUES
  ('research.dirmom.onset_max_age_bars','1')
ON CONFLICT (key) DO NOTHING;
