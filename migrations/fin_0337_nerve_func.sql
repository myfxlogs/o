-- depends_on: fin_0333_nerve_census.sql
-- fin_0337_nerve_func.sql —— O-69400 功能活性神经层·件③登记册升级:
-- 「配管」earn 停泊环入册为功能神经族首刀——func_ticket=earn_sweep
-- 钉功能证据链（件② digest 量表行 verdict 机读契约），invariant
-- 列从文本声明升级为可求值判据：vital=搏动在∧(行动在∨有据饥饿在)，
-- 两证据链皆断=census vital=fdead 死因F→crit 升件（病案=earn 梯链
-- 13 天零扫机械搏动不止功能全死无人知——69100 守机械活性本层补功能活性）。
-- 原动态 organ:配管 行被登记册同名覆盖（census ②段 regIDs 跳过——
-- 判读口径由本行接管，beat_src 不变 roster:配管）。

UPDATE app_config SET value = jsonb_set(value, '{nerves}',
    (value->'nerves') || '[
      {"id":"配管","kind":"organ","period_s":30,"crit":true,
       "beat_src":"roster:配管","func_ticket":"earn_sweep",
       "invariant":"功能活性型——搏动在∧(行动在∨有据饥饿在):digest verdict∈{action,action_fail,warrant}为活;starved/断供/契约破=功能死",
       "desc":"earn停泊环——闲资扫货/赎回摆渡/残币处置+现率采集(O-69400 功能神经族首刀;机械活性=roster心跳,功能活性=digest判词链)"}
    ]'::jsonb)
WHERE key = 'ops.nerve_registry';
