-- fin_0283 O-47396 xmglobal map闸方言错值根修——bridge.xvenue.map 的 m 尾值
-- 改 XM 真符 # 尾。案情：fin_0024 为 Exness 单户所写 BTCUSDm/ETHUSDm/SOLUSDm
-- 后被沿用，xmglobal(login 110660304) broker 自报表方言=# 尾
-- （bridge.xmglobal.symbols 177符种子 fin_0271 在册：BTCUSD#/ETHUSD#/SOLUSD#
-- 三值实测在列）——map闸每拍 fail-closed「落闸值越自报表」。
-- 施工走迁移非 dmwrite：bridge.*=采集基建面 fail-closed owner 域键
-- （fin_0167 risk.dir.*/fin_0024 携值先例=部署件携值合法径）。
-- exec.cfd_map.BTC-USDT-SWAP 同值 m 尾**不动**（spec 硬界+消费面取证：
-- 生产执行径 xvenueOpen 全走 fin_symbol_dialect(fin_0249 确认行)+
-- dial.VenueSymbol——exec.cfd_map.* 全仓零活读者仅 sizing.go 错误串文案
-- 与 openfirst 废径注释；Exness 复启仍须 m 尾，禁一刀切改#）。
-- fin_symbol_dialect xmglobal 确认行不动；exec.xvenue_open=false 不在票面。
UPDATE app_config SET value='{"BTC-USDT-SWAP":"BTCUSD#","ETH-USDT-SWAP":"ETHUSD#","SOL-USDT-SWAP":"SOLUSD#"}'::jsonb
WHERE key='bridge.xvenue.map';
