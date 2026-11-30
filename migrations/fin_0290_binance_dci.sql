-- fin_0290_binance_dci.sql —— O-49818 binance DCI 面判据键（app_config
-- fin 链正本——md 侧桥接同读，hyp_sweep 同例）。
-- research.dcd.binance_pairs=DCI 枚举对清单（base-quote 规范对，逗号分
-- 隔；每对产 CALL 锁基币+PUT 锁计价币两向）。缺省消费侧回落 BTC-USDT
-- 单对——键在=扩面通道（ETH/BNB 等对业主扩列即枚举）。
INSERT INTO app_config(key,value) VALUES
  ('research.dcd.binance_pairs','"BTC-USDT"')
ON CONFLICT (key) DO NOTHING;
