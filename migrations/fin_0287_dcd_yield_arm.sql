-- fin_0287 O-49274 DCD选品臂+挖矿BTC比价面判据键落册——双条件放行律
-- 参数+比价面拍距/模型参数显式在册（热启可调，码内缺省同值兜底——
-- 判词钦定锚定值非可缺判据故不 fail-closed，落册=可审计+热启径）。
-- 锚价 yield_anchor_px=0=未报业主锚→现价×anchor_mult 起步档；
-- 业主报锚>0 即覆盖（C/P 同锚——P 折扣买价律对称）。
-- btc_disp.enabled=1 在岗（缺省在岗——业主令比价面常驻供裁定；
-- 停用=置 0 热启即让位）。
INSERT INTO app_config(key,value,updated_by) VALUES
  ('research.dcd.yield_anchor_mult', '1.15', 'fin_0287'),
  ('research.dcd.yield_apr_mult', '3', 'fin_0287'),
  ('research.dcd.yield_anchor_px', '0', 'fin_0287'),
  ('research.btc_disp.enabled', '1', 'fin_0287'),
  ('research.btc_disp.interval_min', '30', 'fin_0287'),
  ('research.btc_disp.horizon_days', '30', 'fin_0287'),
  ('research.btc_disp.sigma', '0.6', 'fin_0287'),
  ('research.btc_disp.fee_bps', '10', 'fin_0287')
ON CONFLICT (key) DO NOTHING;
