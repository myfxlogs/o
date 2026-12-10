-- fin_0397_unit_registry_verdict.sql —— O-100009 裁定机单元对建制登记
-- （ops.unit_registry）：o-verdict.timer/.service 补登——新裁定唤起链
--   落地即入册，unit_watch 差分落账=停摆可见（O-99960「入仓≠装机」
--   双盲区根修同型——登记表缺席=unit_watch 结构性盲区）。
--   追加式 jsonb 拼接（非全量重写）——并发在飞支同改 units 数组不互覆；
--   @> 幂等闸=重复 apply 零增行。
UPDATE app_config SET value = jsonb_set(
  value, '{units}',
  (value->'units') ||
  '[{"unit":"o-verdict.timer","expect_active":"active","expect_enabled":"enabled"},
    {"unit":"o-verdict-dispatch.service","expect_enabled":"static"}]'::jsonb)
WHERE key = 'ops.unit_registry'
  AND NOT (value->'units' @> '[{"unit":"o-verdict.timer"}]'::jsonb);
