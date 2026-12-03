---
schema_version: 2
id: holding-notional-ccy-not-usd
kind: pitfall
risk: high
status: verified
keywords: [fin_holding, notional, 结构单名义额, ccy 计价, USD 折算, rcpHoldingCells, 错值病灶, fail-closed]
scope: [fin_holding.notional 语义面, cmd/core/riskcap_book.go, cmd/core/riskaudit_book2.go, 停泊资产 USD 折算读面]
summary: fin_holding.notional 列语义=「结构单名义额」以 ccy 计价（fin_0013 钦定注释）而非 USD——BTC 结构单行 notional=0.0207 是 BTC 量（≈$1.9k）非 $0.02；存量 rcpHoldingCells 直接当 USD 消费=错值病灶（报小千倍）；审计类新读面只许 stable ccy 把 notional 当 USD 本位，非 stable 无价折算=显缺记名非虚构。
first_seen: 2026-12-03
last_verified: 2026-12-03
skills: []
evidence_refs:
  - type: doc
    ref: migrations/fin_0013_holding.sql:10（notional numeric -- 结构单名义额）
  - type: doc
    ref: cmd/core/riskcap_book.go:160（rcpHoldingCells 直读 notional 为 usd——存量错值面在案）
  - type: server_fact
    source: postgres
    query: "SELECT id,kind,ccy,notional FROM fin_holding WHERE kind='structured_order'"
    observed_at: 2026-12-03T08:14Z
    server_revision: ""
    response_hash: ""
---

## 病灶

`fin_holding.notional` 的钦定语义（fin_0013 迁移注释）=「结构单名义额」——
计价单位是行的 `ccy`，不是 USD。生产实证（2026-12-03）：

```
8544060 | structured_order | USDT | notional=50      -- 50 USDT ≈ $50
8544061 | structured_order | BTC  | notional=0.0207  -- 0.0207 BTC ≈ $1.9k
```

BTC 行若按 USD 直读=$0.0207，真实敞口≈$1,860——**报小 ~9 万倍**。

`rcpHoldingCells`（riskcap 四维帽读面）`case notional != nil: usd = *notional`
无条件当 USD——存量错值面在案（holding 敞口维对该行系统性低估）。

## 修法（O-54618 审计面钦定口径）

- **stable ccy（USDT/USD/USDC/DAI/FDUSD/TUSD——`riskcap.tax.stable` 同名
  单）**：notional/amount 皆可按 USD 本位入值（名义额即美元值）。
- **非 stable ccy**：notional 是 ccy 量非 USD——币价映射不归读面件
  （rcpHoldingCells 注释钦定边界），**不入原子+`insufficient:holding:
  <kind>:<ccy>` 警告记名**——敞口缺席由缺口显形，禁虚构 USD 值。

## 教训

- 读面件消费 `notional` 类语义含混列前，先查迁移注释的钦定语义+生产
  真值样本，别照抄前件口径——「前件这么写」会原样搬运错值病灶。
- 价折算边界（币价映射不归读面件）与「无价=显缺」fail-closed 纪律
  同族——显缺优于错值。

## 遗留面

`rcpHoldingCells` 同源错值未修（B3 shadow 面，非本票面）——另立票
修或等审计面成为权威读面后收编；本条目在案防再照抄。
