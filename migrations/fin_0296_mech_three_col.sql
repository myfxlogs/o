-- fin_0296 机制票三栏契升件类登记（工单#51607——runbook.md:455
-- 「修法/机制类票票面必填 修法候选≥2/被否方案/取舍理由」立案径零机检
-- 根修：desklife 第四面 deskMechThreeCol 探针升件类惧值）：
--   ① ops_esc_valence——mech_three_col 惧值（近7d未销机制票修法候选
--   枚举全缺→单次升件，退件/补栏交裁）。
INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('mech_three_col', 50, '机制票三栏契破口——近7d未销机制票修法候选枚举全缺单次升件（工单#51607）')
ON CONFLICT (esc_key) DO UPDATE SET weight=EXCLUDED.weight, note=EXCLUDED.note;
