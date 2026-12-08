-- depends_on: fin_0363_mig_alloc.sql
-- fin_0366_posattr_watch.sql —— O-70600 订单归因守望配套（业主令
--   2026-12-12「每票记开/平仓理由」验收机械化）：
--   ops_esc_valence 惧值登记「订单归因/reason_missing」——pending
--   视图 valence 只认 class/scope 权表；归因缺席=钱径记忆面断供
--   （复盘/教训矿工唯一教材断链），按 commercial_stall=90 同档
--   近急症位登记 85——低于 cognition_dead=95 高于 adj_overdue=60。
--   零新表——INSERT-only 迁移，domain.tsv 无需登记。

INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
 ('订单归因/reason_missing',85,'O-70600 订单归因缺席哨——cutoff后开/平侧归因缺位=写径断实证，归唤知查断点/补账/判废')
ON CONFLICT (esc_key) DO UPDATE SET weight=EXCLUDED.weight, note=EXCLUDED.note;
