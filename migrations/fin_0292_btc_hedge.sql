-- fin_0292 BTC 挖矿对冲覆盖件阈键（工单O-41030——hedge overlay：
-- 业主已挖出未卖出 BTC 库存中性化=OKX BTC-USDT-SWAP 永续空腿常驻
-- 覆盖；非策略不走 eval 生命周期）：
--   ratio∈(0,1] 钦定缺省1.0=100%卖价锁死（>1=方向放大禁线代码层
--   fail-closed）；beat_ivl_s=再平衡拍距；min_diff_btc=调仓死区
--   （并 venue minSz×ctVal 下限取大）；inv_stale_h=库存报账陈旧阈
--   （超龄跳拍不动仓——报账停更不许静默沿用旧库存）；gap_alert_ivl_s
--   =覆盖缺口告警间隔。热改走 app_config UPDATE，无部署窗。
INSERT INTO app_config(key,value) VALUES
 ('hedge.inst_id','"BTC-USDT-SWAP"'), -- value=jsonb——串值须 JSON 引号（'1' 数字裸值合法，'BTC-…' 裸串非法 SQLSTATE 22P02 实证）
 ('hedge.ratio','1.0'),
 ('hedge.beat_ivl_s','300'),
 ('hedge.min_diff_btc','0.001'),
 ('hedge.inv_stale_h','72'),
 ('hedge.gap_alert_ivl_s','21600')
ON CONFLICT (key) DO NOTHING;
