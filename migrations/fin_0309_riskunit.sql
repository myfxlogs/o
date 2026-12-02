-- fin_0309_riskunit.sql —— 工单O-54602 B1：风险单位 canonical shadow 旁路
--   参数种子（riskunit.* 键域——config-write-domain.tsv 册 dm 域）。
--
-- 键谱：
--   riskunit.shadow.*          旁路本体拍参（enabled/interval_min/ref_f 网格）
--   riskunit.fam.<tmpl>.r_unit_usd        族口径 R_unit——「1 单位最大可信亏损」
--                                         （回测最坏单笔/结构出场最坏+滑点，非理论止损距）
--   riskunit.fam.<tmpl>.unit_notional_usd 族口径 1 单位名义（最小腿名义——族面钦定形）
--   riskunit.inst.<inst>.r_unit_usd       inst 级兜底（venue 直开仓无策略族键场景）
-- 缺省=键不存在→shadow 行 r_unit=unset 记 no_runit 拒键（fail-closed 不虚造读数）。

INSERT INTO app_config(key,value) VALUES
 ('riskunit.shadow.enabled','true'),
 ('riskunit.shadow.interval_min','60'),
 ('riskunit.shadow.ref_f','[0.05,0.10,0.25]'),
 -- dir 族：R_unit 运行时解析（LegShape 判形→unit_notional×(dir.stop_frac+friction_rt)）
 --   只需 unit_notional——dir_perp_mom/perp-trend-daily 最小腿名义=OKX perp 1 张≈$10；
 --   mt5_dir_mom CFD 0.01 手名义因品种异——EXR 主对 0.01 手≈$50 种子（approx 载注）
 ('riskunit.fam.dir_perp_mom.unit_notional_usd','10'),
 ('riskunit.fam.perp-trend-daily.unit_notional_usd','10'),
 ('riskunit.fam.mt5_dir_mom.unit_notional_usd','50'),
 -- gold_donchian（O-54600 paper 族——同属 dir 形）：1 单位=0.01 手=1oz≈$3600；
 --   R_unit=回测实证最坏单笔 $489.25/oz（2026-02~12 全窗 203 棒 n=1 完成腿——
 --   样本薄标 seed_n1；杆位另随 evidence 换签，此键=C 线人工判据种子）
 ('riskunit.fam.gold_donchian.unit_notional_usd','3600'),
 ('riskunit.fam.gold_donchian.r_unit_usd','489.25'),
 -- funding-hedge：1 单位=单腿最小名义 $10；R_unit=翻转税+腿背离最坏≈名义 1%（种子）
 ('riskunit.fam.funding-hedge.unit_notional_usd','10'),
 ('riskunit.fam.funding-hedge.r_unit_usd','0.10'),
 -- xvenue-carry：1 单位=单腿最小名义 $10；R_unit=跨 venue 腿背离最坏≈2%（种子）
 ('riskunit.fam.xvenue-carry.unit_notional_usd','10'),
 ('riskunit.fam.xvenue-carry.r_unit_usd','0.20'),
 -- grid_spot：1 单位=单层 line_notional $10；R_unit=全穿浮亏/层≈带宽穿越×名义 20%（种子）
 ('riskunit.fam.grid_spot.unit_notional_usd','10'),
 ('riskunit.fam.grid_spot.r_unit_usd','2.00'),
 -- dcd_call/dcd_put：1 单位=1 合约；R_unit=premium 全额（买入期权 max loss 有界钦定口径）
 ('riskunit.fam.dcd_call.unit_notional_usd','10'),
 ('riskunit.fam.dcd_call.r_unit_usd','10'),
 ('riskunit.fam.dcd_put.unit_notional_usd','10'),
 ('riskunit.fam.dcd_put.r_unit_usd','10'),
 -- basis 族：1 单位=单腿最小名义 $10；R_unit=基差最差翻转+翻仓税≈1.5%（种子）
 ('riskunit.fam.quarter_basis_long.unit_notional_usd','10'),
 ('riskunit.fam.quarter_basis_long.r_unit_usd','0.15'),
 ('riskunit.fam.perp_quarter_spread.unit_notional_usd','10'),
 ('riskunit.fam.perp_quarter_spread.r_unit_usd','0.15'),
 ('riskunit.fam.quarter-calendar-spread.unit_notional_usd','10'),
 ('riskunit.fam.quarter-calendar-spread.r_unit_usd','0.15'),
 -- inst 级兜底：GOLD# 探针真仓（venue 直开无策略族）R_unit 同 gold_donchian 实证种子
 ('riskunit.inst.GOLD#.r_unit_usd','489.25'),
 ('riskunit.inst.GOLD#.unit_notional_usd','3600')
ON CONFLICT(key) DO NOTHING;
