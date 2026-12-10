-- fin_0392_unit_registry_escfile.sql —— O-99960 机器立案环单元对建制登记
-- （ops.unit_registry）：o-escfile.timer/.service 补登——O-70870 落地后
--   单元对零安装静默死亡实证（deploy/ 件在仓、systemd 面从未装机、
--   立案环 12-09 01:47 后零拍、unit_watch 注册表缺席=盲区）；登记后
--   unit_watch 差分落账=停摆可见，opstool_reconcile 收养对件=自举+自愈。
--   追加式 jsonb 拼接（非全量重写）——并发在飞支同改 units 数组不互覆；
--   @> 幂等闸=重复 apply 零增行。
UPDATE app_config SET value = jsonb_set(
  value, '{units}',
  (value->'units') ||
  '[{"unit":"o-escfile.timer","expect_active":"active","expect_enabled":"enabled"},
    {"unit":"o-escfile.service","expect_enabled":"static"}]'::jsonb)
WHERE key = 'ops.unit_registry'
  AND NOT (value->'units' @> '[{"unit":"o-escfile.timer"}]'::jsonb);
