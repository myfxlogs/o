---
schema_version: 2
id: convert-bill-unmapped-should-land-trading
kind: pitfall
risk: medium
status: verified
keywords: [unmapped_bill, okx:legacy, okx:trading, fin_cashflow, fin_recon_component, convert, type27, type28, account_id, O-100024]
scope: [internal/ledger/funding, internal/ledger]
summary: /account/bills convert 型 bill(type27/28)投影 unmapped_bill
  曾被 fin_cashflow_account_default 触发器统一兜底落 okx:legacy——
  但该族 bill 物理户=okx:trading（convert 所得 USDT+标的出同户
  自闭环，对家方向无需推断），归 legacy 致 trading 户 USDT 账实差
  +50.2814176781 持续非零（fin_recon_component 每拍实证）。修法=
  账源自带户籍显式归户（postAcct 显式 account_id），余型维持
  legacy 隔离区。
date: 2026-12-11
source: 工单O-100024（USDT convert所得账户落位失真——recon cash_diff
  @okx:trading USDT 逐分实证值=50.28141767809939 与 type27 convert
  bills BalChg 合计逐分不差）
---

# unmapped_bill 隔离区兜底 vs 账源自带户籍——convert 型 bill 归户判据

**病灶**（2026-12-11 实证）：`fin_cashflow_account_default` 触发器对
`venue='okx' AND kind IN ('recon_adjust','unmapped_bill')` 一律归
`okx:legacy`——设计意图=「对家方向不可推断故单边落冻结户，禁进任何
活跃户」（O-70690）。此律对**方向真不可推断**的型族成立（如
/asset/bills funding 户账单 ab- 前缀——对家在 funding 户但方向
需推断），但对 **/account/bills convert 型 bill（type27/28，subType
318/319/236/237）** 成立与否要看账源语义：

- `/account/bills` 拉的是 **trading 账户** 的 bill——bill 行的
  BalChg 本身就是 trading 户余额变动实账，物理户=okx:trading
  是账源自带事实非推断
- convert 所得腿成对出现（标的出 + 报价币入），同户自闭环——
  不存在「对家方向不可推断」的孤儿腿

**失真面**：USDT convert 所得 +50.28141767809939 落 legacy→
`okx:trading` 账净缺该额→`fin_recon_component` cash_diff 每拍
持续非零=永久告警噪声+trading 户 net 不可信（venue 净额对、
户级净额歪）。recon 差值与 type27 convert bills BalChg 合计
**逐分不差**=归因实证锚。

**判据**（防再犯）：unmapped_bill 落 legacy 前先问三问——

1. **账源自带户籍吗**？bill 源自带账户域（/account/bills=trading、
   /asset/bills=funding）→ 自带户籍优先于隔离区兜底
2. **对家方向真不可推断吗**？convert 同户自闭环/划转双边已簿
   （sub11/12 排外）→ 单边孤儿假设不成立
3. **venue 读得出该户吗**？okx:legacy 无 venue 对照面=永久
   账实差不可自愈；okx:trading 有 eq 对照=recon 可收敛

**修法**（O-100024 落地）：`postAcct` 显式 account_id 径——
convert 型集（type27/28）unmapped 残差腿直归 `okx:trading`；
余型维持 acct="" 交触发器 legacy。既有存量行用迁移
`fin_0403` UPDATE 更正 account_id（维度更正非金额修正——venue
级净额不变，同 venue 同额异户）。

**禁反向「修」**：勿把 legacy 触发器 CASE 改成「unmapped_bill
全归 trading」——/asset/bills funding 户账单对家方向不可推断，
落 trading 会把 funding 户异动污染进 trading 账净（更隐蔽的
失真）。隔离区存在的价值=对不可推断族的诚实隔离。
