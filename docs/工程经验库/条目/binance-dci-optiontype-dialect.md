---
schema_version: 2
id: binance-dci-optiontype-dialect
kind: pitfall
risk: high
status: verified
keywords: [binance, DCI, dci/product/list, optionType, optType, -1102, 参数名方言, OKX串面, venue归属, feed错误, O-52057]
scope: [internal/trading/binanceexec dci, cmd/research binance_dci, internal/research/dcd]
mech: [mech#同名不同券]
summary: Binance DCI product/list 的方向参名=optionType——O-49818 实装时从 OKX DCD 方言(optType)串面照抄，自 11-30 上线起 CALL/PUT 枚举全谱 -1102 Mandatory parameter 'optionType' 而错径裸词「dci CALL USDT/BTC」无 venue/surface 归属被误读成 okx/dcd 失败；参数名属协议面载荷，swagger/同 venue 他端点先例不可代证，下「参名对」结论前必须签名实探对照；feed/面级错误与日志必须恒携 venue/surface/pair 三段
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: []
evidence_refs:
  - type: task
    ref: O-52057（binance DCI optionType 参名根修——-1102 枚举死谱根因）
  - type: probe
    ref: "OCI binance.ro 只读实探：optType→-1102 Mandatory parameter 'optionType'(CALL/PUT 双谱)；optionType→200 total≈533/538 BTC-USDT；pageSize=200→-1102(上限100)；包络={total,list}"
  - type: kb
    ref: binance-dci-surface-dialect（勘误姊妹条——该档 optType 记法同源自此病灶）
---

# Binance DCI 方向参名=optionType 非 optType（O-52057）

## 病灶

`DCIProductList` 实装时把方向参名写成 `optType`——OKX DCD
`GET /api/v5/finance/sfp/dcd/products` 方向的方言词直接串面。
Binance 端点文档名是 `optionType`（与响应行字段同名），生产自部署
起每次枚举 `binance code=-1102 Mandatory parameter 'optionType' was
not sent`，binance/dci 面产品宇宙全灭。

## 实探对照（OCI binance.ro 只读，2026-12-01）

| 请求 | 结果 |
|---|---|
| `optType=CALL/PUT` | -1102 Mandatory parameter 'optionType' |
| `optionType=CALL` ex=USDT inv=BTC | 200，total≈533，list 10 行/页 |
| `optionType=PUT` ex=BTC inv=USDT | 200，total≈538 |
| `pageSize=200` | -1102（上限 100） |
| `pageSize=100&pageIndex=3` | 200（翻页可用） |

响应包络 `{total,list[]}`；行字段 optionType/apr(百分数串)/minAmount/
maxAmount/strikePrice/settleDate/purchaseEndTime/canPurchase 与结构体
对齐。exercisedCoin/investCoin 语义同 binance-dci-surface-dialect 档。

## 判据（可复用）

- **参数名是协议面载荷**——跨 venue 同族端点的参名方言互不通约，
  照抄/凭 swagger 印象/以响应字段名反推请求参名都不可代证；
  签名只读实探一发 = -1102 或 200 五秒定案（协议面取证律同例）。
- **错径必须携归属**——本坑次要病灶：feed 裸错 `dci CALL USDT/BTC`
  无 venue/surface，排障时被误读成 okx/dcd 面败；venue 面级错误与
  日志恒携 `venue/surface/pair/方向/exercised/invest`，runner 面级
  「面 %s」一律补 venue（`面 binance/dci` 形）。
- 拒因词消费面防漂移：eval 拒因 `insufficient_balance` 更名
  `notional_cap_below_min`（语义=avail×notional_pct 名义上限<最小申购额
  ——本金×阈双因非纯余量），下游分类面（hunger opendrought 本金层
  推定）须新旧双词兼容，史卡不迁移。
