-- 0051 O-70470 Earn 分层停泊 tier2 收益层配置键（诊断①结构缺口根修：
-- 备付金泊活期~1%永不参评 DCD 13-72% APR 面）。分层模型：
--   tier0=交易户保证金缓冲（既有 floor+positionCover 量扣截量，零改）；
--   tier1=活期流动性备付（tier1_reserve_usd 保底 T+0 应战硬约束）；
--   tier2=收益增强层（DCD P 向锁 USDT 卖 put，锁仓≤30d，cap+clip 上限，
--         单 uly 方向不叠；DCD 接盘风险=strike 成本+本金界全载决策行）。
-- 单位律：*_usd=USDT 名义；*_pct/*_apr=分数实（0.08=8%——valFrac 域同律）。
INSERT INTO app_config(key,value) VALUES
  ('earn.tier2_enabled',      'true'),
  ('earn.tier1_reserve_usd',  '"2000"'),
  ('earn.tier2_max_usd',      '"4000"'),
  ('earn.tier2_clip_usd',     '"1000"'),
  ('earn.tier2_min_apr',      '"0.05"'),
  ('earn.tier2_min_dist_pct', '"0.08"')
ON CONFLICT (key) DO NOTHING;
