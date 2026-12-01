-- fin_0302_binance_dci_exec_templates.sql —— O-52778 币安 DCI 自动申购
-- 授权名单键：research.binance_dci.exec_templates（JSON 字符串数组，
-- owner 写域——真钱自动申购模板范围=业主钦定裁 ops_event#51029 只裁
-- BTC-C=dcd_call；PUT 用币安 USDT 申购超裁范围，名单外零消费）。
-- 种子=["dcd_call"]；消费面缺省同值回落（键缺/读败/空数组=CALL-only
-- fail-closed 不放宽——禁把缺省放宽含 dcd_put）。
INSERT INTO app_config(key,value) VALUES
  ('research.binance_dci.exec_templates','["dcd_call"]')
ON CONFLICT (key) DO NOTHING;
