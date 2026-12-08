---
schema_version: 2
id: venue-notional-sz-is-lock-ccy-not-usd
kind: pitfall
risk: critical
status: verified
keywords: [notionalSz, DcdQuote, 币本位, 锁仓币, BTC, USDT, 超额下单, dcdexec, venue 三参, 折算, 摆渡币种化]
scope: [internal/trading/dcdexec, OKX DCD quote/trade 径, earn tier2 BTC-C 臂, venue 名义额参数语义面]
mech: [口径随消费]
immune_layer: [canon, 机制防呆]
summary: venue 下单名义额参数（OKX DCD quote notionalSz）语义=锁仓币本位数量非 USD 值——把 USD 名义直传=按 BTC 价放大 ~4.7 万倍超额下单（BTC-USDT-261225-95000-C 实证 notionalSz=0.0207=BTC 量）；币种参数化三律=USD 稳定币闭集 NotionalUSD 原义直通/crypto 锁仓币须 spot 折算截 8dp/摆渡域全币种化+crypto 无赎回缝 trading 不足 fail-closed。
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: commit
    ref: O-70630（fix/70630-btc-tier2）
  - type: doc
    ref: internal/trading/dcdexec/ccy.go:24（resolveNotionalSz 币本位裁定件）
  - type: doc
    ref: internal/trading/dcdexec/ferry.go:23（ferryIfNeeded 全币种摆渡）
  - type: review_signature
    ref: COS 裁定 O-70630 Q1-Q3（2026-12-08）
---

## 事实/症状

O-70630 勘察实证：OKX DCD `notionalSz` 参数=**锁仓币本位数量**（币本位
非 USD 名义值）——BTC-USDT-261225-95000-C 在架产品 notionalSz=0.0207
即 0.0207 BTC（≈$1.6k @48k）而非 $0.02。旧径 `Sz(spec.NotionalUSD)`
把 USD 名义当 BTC 额传=名义额放大 ~4.7 万倍（BTC 价倍数）——若 BTC 臂
按 $450 clip 部署会向 venue 报 ~2.1 万 BTC 名义（≈$10 亿）=结构性超额
下单病灶，同族先例=fin_holding.notional ccy 计价坑
（holding-notional-ccy-not-usd）。

连带病灶同根：摆渡域 `if notionalCcy=="USDT"` 硬编码——非 USDT 锁仓币
静默跳过 funding 户补足径，trading 户不足时无兜底（旧注释自承
「ccy 计价尺度换算另票」=缺口挂账未修）。

## 根因或策略解释

venue 三参（notionalSz/notionalCcy/quoteCcy）语义面=币本位合约族通则：
名义额以**锁仓币**计量，USD 值只是记账/风控口径。消费端把记账口径
（NotionalUSD）直当 venue 参数=口径随消费错配。单本位假设（USDT-only）
渗入钱径各环节：quote 参数/摆渡币种/容差 eps/腿标——任一处硬编码
USDT 都是同一病灶的不同切面。

## 处置

三件套（O-70630 落地）：

1. `resolveNotionalSz`（ccy.go）：spec.NotionalSz 显式给=直通（臂侧按
   新鲜 spot 预折）；空=USD 稳定币闭集取 NotionalUSD 原义零漂移，
   crypto 锁仓币按 md_dcd_product 最新 spot 折算 USD/spot 截 8dp，
   缺 spot/非正 fail-closed 不臆造。
2. `ferryIfNeeded`（ferry.go）：摆渡域 USDT-only→全 notionalCcy——
   needCcy/ccyEps 参数化（USD 稳定币原值零漂移；crypto 容差 1e-9/1e-8
   对齐 venue 8dp 精度）；crypto 锁仓币 trading 不足=无赎回缝
   fail-closed 如实败（禁臆赎他币）。
3. 腿标如实分记：crypto 锁仓币 C 向=dcd_call_sell（covered call 卖权
   形）；USDT 锁仓 C 向=dcd_call_buy 原义不动。

## 证据

- check: `go test ./internal/trading/dcdexec -run TestDcdExecBtc`（桩测
  锚=quote sz BTC 额/摆渡币种/确认闸 ccy/腿标）
- result: 4/4 绿（ccy_test.go）；earn 侧 BTC 臂 6/6 绿（tier_btc_test.go）
- ref: commit O-70630 fix/70630-btc-tier2

## 反证条件

- check: venue 文档/新代币实测 notionalSz 语义变更（如改收 USD 值或
  index 价基）
- falsifies_when: 实测某 crypto 锁仓币产品 notionalSz 接受/要求 USD
  名义值——则折算径反向成病灶，须按 venue 实证重裁

## 适用边界

- 本条目判据域=OKX DCD quote/trade 三参+earn tier2 执行径；他 venue
  （Binance DCI 等）名义额语义须各自实证不类推。
- USD 稳定币闭集（usdStableCcy/ccy.go）外新增稳定币须入集——集外
  币种一律走折算径（保守向：折算错=数量级可见错，直通错=币价倍静默错）。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：币本位参数语义坑无运行时量表适配——防呆=resolveNotionalSz
  fail-closed+桩测锚（免疫层=机制防呆已在码，canon 层=本条目）。
