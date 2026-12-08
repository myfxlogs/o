-- 0376 O-70630 BTC 本位 tier2-C 臂可用量键（业主情报硬约束
-- 2026-12-08：BTC=挖矿天然现货，1/3 周期解锁可用≈0.034BTC 非全量
-- 0.1028——sizing/验收按此基数；超配=动用未解锁本金=红线外）。
-- 码内顶夹 btcUsableFracCap=1/3：配置可下调（机器择时自裁）不可
-- 上调；缺键/非正=fail-closed 不部署（同 fin_0375 全键必需律）。
INSERT INTO app_config(key,value) VALUES
  ('earn.tier2_btc_usable_frac','"0.3333333333"')
ON CONFLICT (key) DO NOTHING;
