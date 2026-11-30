-- fin_0289 O-49732 泛化机会面扫描臂判据键落册——五面统一 net_apr
-- 排序量表的拍距/开关/价差模型参数显式在册（热启可调，码内缺省
-- 同值兜底——缺席不炸臂，落册=可审计+热启径）。
-- enabled=1 在岗（缺省在岗——机会面常驻供裁定；停用=置 0 热启即让位）；
-- interval_min=60 慢拍（机会面无推送事件源——周期枚举唯一径）；
-- spread_fee_bps=10 双边 taker 费基（×2 折算 net——OKX 常规档口径）；
-- spread_horizon_days=7 年化假设窗（价差边非真 APR——菜单口径假设
-- 显式标注 risk_label，非预测值）。
INSERT INTO app_config(key,value,updated_by) VALUES
  ('research.oppsurface.enabled', '1', 'fin_0289'),
  ('research.oppsurface.interval_min', '60', 'fin_0289'),
  ('research.oppsurface.spread_fee_bps', '10', 'fin_0289'),
  ('research.oppsurface.spread_horizon_days', '7', 'fin_0289'),
  ('oppsurface.scan_timeout_s', '480', 'fin_0289')
ON CONFLICT (key) DO NOTHING;
