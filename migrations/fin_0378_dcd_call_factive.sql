-- 0378 O-70630E dcd_call 族帽键配（复审残欠#85213 启用前置件）——
-- NotionalSz×riskcap 缩水脱耦码件同 commit 落地后帽方可安全激活：
-- 显式 sz 按 Eff/Want 比例重算截 8dp（旧径透传=帽越单根修）。
-- f_active 取值=沿现行四族统一种子 0.05 先例（funding-hedge/grid_spot/
-- mt5_dir_mom/stake-carry 全 0.05——dm 域键 riskunit.* 可调，业主可
-- 覆写）；dcd_put 族不动（USDT-P 臂 sz 空径本无透传耦伤，配键与否
-- 归业主另裁）。激活效应=单笔名义帽 floor(NAV×0.05/r_unit)×uNot——
-- dcd_call r_unit=uNot=$10 族口径，帽<1 单位=拒开如实报。
INSERT INTO app_config(key,value) VALUES
 ('riskunit.fam.dcd_call.f_active','0.05')
ON CONFLICT (key) DO NOTHING;
