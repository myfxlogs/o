-- depends_on: fin_0321_riskaudit_keys.sql
-- fin_0323_mktstruct_valence.sql —— O-60730 市场结构探针 valence 种键
-- （canonical=docs/designs/market-structure-probe.md §5 钦定——valence
--   分级=持仓面>全宇宙主流>长尾；长尾不扫故零低 valence 档；fin_0177
--   惧值面 esc_key=class∨class/scope，未登记=基线50）：
--     market_structure_pos  持仓面品种事件=85（离钱近——O持有什么就该
--                            对什么最敏感，dir_mom 山寨中层仓正属此）
--     market_structure      全宇宙 covered 事件=65（市场外部世界硬事件
--                            基线高于内务噪音档、低于钱径动作档）
INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('market_structure_pos',85,'持仓面品种市场结构事件——O持有什么就对什么最敏感（O-60730）'),
  ('market_structure',65,'全宇宙主流层市场结构事件（O-60730——破位/崩涨/量异事实帧）')
ON CONFLICT (esc_key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM ops_esc_valence WHERE esc_key IN
--     ('market_structure_pos','market_structure');
