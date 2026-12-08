-- 0375 O-70630 BTC 本位 tier2-C 臂配置键（covered call 收益层——BTC
-- 本金峰值部署面；COS 裁定：C 向 covered call 正解+守
-- research.dcd.yield_anchor_px=82000 业主锚，strike<82k 一律禁）。
-- 键面全必需缺一=fail-closed 不部署（同 fin_0359 tier2Config 律）；
-- enabled 默认 false——码件先落、部署由业主/处置席按验收节奏开。
-- 单位律：*_usd=USD 名义域（BTC 额=notionalUSD/spot 折算——BTC 现价
-- ~47.9k 时 0.1028 BTC 本金≈$4.9k，max 6000 覆盖全额）；
-- *_apr/*_pct=分数实；term_max_days=候选期上限（锚守档实测 199-290d
-- 远期档，400 日界含全谱）。
INSERT INTO app_config(key,value) VALUES
  ('earn.tier2_btc_enabled',      'false'),
  ('earn.tier2_btc_max_usd',      '"6000"'),
  ('earn.tier2_btc_clip_usd',     '"450"'),
  ('earn.tier2_btc_min_apr',      '"0.03"'),
  ('earn.tier2_btc_min_dist_pct', '"0.05"'),
  ('earn.tier2_btc_term_max_days','"400"')
ON CONFLICT (key) DO NOTHING;
