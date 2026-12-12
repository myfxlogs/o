---
schema_version: 2
id: venue-chained-transfer-legs-differ-in-precision
kind: pitfall
risk: low
status: verified
keywords: [acct_transfer, unmapped_bill, okx:legacy, balChg, venue截断, chained transfer, earn→funding→trading, O-100025, 取证判据]
scope: [internal/ledger/funding, OKX资金面簿记, 取证方法]
summary: 「双腿末位舍入不对称」立案实证证伪——OKX earn→funding→
  trading 链式划转两腿 venue 自带精度不同（腿1全精度17位/腿2截
  8位余尘6.27e-9留funding户），非我方写径 round/trunc 不对称；
  双腿守恒判据=同 source_ref 配对 Σ=0，跨源行同值相近≠同一事件。
date: 2026-12-11
source: 工单O-100025（earn DOGE=-295.40629477626686 vs legacy
  -295.40629477 疑一腿round一腿trunc——raw JSON+46对全量对拍证伪）
---

# venue 链式划转腿精度不对称——写径无罪的取证判据

**案情**（2026-12-10 实证）：DOGE 295.40629477626686 从 earn 经
funding 到 trading 再 convert 卖 USDT——看似「earn 腿全精度 vs
legacy 腿截断」的双腿舍入不对称，实为**三个不同源行事件**：

| 时刻 | bill | type | 实体 | 金额精度 |
|---|---|---|---|---|
| 17:09:44 | 24772310 | 76 | earn→funding | `295.4062947762668507` 全精度 |
| 17:10:16 | 24772512 | 131 | funding→trading | `-295.40629477` 截 8 位 |
| 17:10:38 | 24772613 | 27/319 | DOGE→USDT convert | `-295.40629477` 截 8 位 |

**venue 侧真相**（raw JSON 实证）：type131 腿 venue 自己就发
`balChg:"-295.40629477"`，且 `"bal":"0.0000000062668507"`——
**venue 截断第二腿划转额，6.27e-9 DOGE 尘真实留在 funding 户**。
我方账逐分跟踪此尘（funding 净残=+6.2668507e-9=venue 余额
逐分不差）——非 bug 是 venue 行为如实入账。

**写径无罪三证**：

1. **双腿配对守恒**：全库 46 对 acct_transfer 按 source_ref
   分组 `sum(amount)=0` 精确成立零违例——postPair 写
   `balChg`/`-balChg` 浮点精确互反，结构性不可能不对称
2. **同源行同额**：立案所比两行 source_ref 不同（24772310 vs
   24772613）——「同额」是值相近假象，非同一事件双腿
3. **raw 优先**：怀疑写径前先查 `fin_venue_bill.raw->>'balChg'`
   ——venue 原文即截断则写径无罪；我方 bal_chg 列 NUMERIC
   存解析值与 raw 一致即解析无损

**判据**（防再立案）：

- 双腿对称验收=**同 source_ref** 配对 `Σamount=0`（精确零，
  非 1e-9 容差——numeric 精确互反和恒 0，容差会放跑末位病灶）
- 跨源行金额相近≠双腿——链式划转各腿是独立 venue 事件，
  venue 可对各腿给不同精度（OKX 实证截 8 位惯例）
- venue 截断留尘=真金残账非失真——账跟 venue bal 逐分一致时
  recon 不报差是正确行为，勿「修」账去迁就直觉对称

**关联**：`convert-bill-unmapped-should-land-trading`（同案链——
convert 腿曾落 legacy 即 O-100024 已修）。
