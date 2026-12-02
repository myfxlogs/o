-- fin_0311_grid_inventory_skew.sql —— 工单O-54607：网格库存 skew 代理 observe
--   影子档键种子（grid.inventory.* 键域——config-write-domain.tsv 册 dm 域）。
--
-- 蓝本：docs/research/oss-batch4-inventory-skew.md §3.1 决策层 skew 代理
--   +docs/research/skew-counterfactual-replay.md §4 判词档③（EV=保险形非 alpha）。
-- 禁线：参数无自然钦定点——全配置键播种禁代码字面量（业主令 2026-12-02）；
--   tighten/flatten 两档只注册键不实现（observe 唯一生效档，假想动作只记不执）。

INSERT INTO app_config(key,value) VALUES
 -- 库存目标基币占比——缺省 0.5=54605 参数矩阵中值非钦定（C 线证据阶梯定夺）
 ('grid.inventory.target_base_pct','0.5'),
 -- 偏离带——缺省 0.4 对应 54604 实证 dev 常超 +40%（>band=越带,>2×band=极端）
 ('grid.inventory.band_pct','0.4'),
 -- 动作档——observe 唯一生效档（tighten/flatten 注册未实现：假想动作只记不执）
 ('grid.inventory.action','"observe"')
ON CONFLICT(key) DO NOTHING;
