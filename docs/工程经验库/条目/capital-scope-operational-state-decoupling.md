---
id: capital-scope-operational-state-decoupling
title: 资本退役≠账户归属改道——operational metadata 不许迁移静默代办 Retire
kind: pit
date: 2026-12-10
source: O-99980 landpipe verify 红实证（fin_0391 UPDATE fin_account closed→6 测红）
---

# operational↔资本生命周期解耦（O-99980 返工实证）

**坑形**：资本范围 SSOT（fin_capital_scope）管「哪些算 O 的钱」，
fin_account.state 管「归户/活跃集 operational 真值」——两层解耦。
fin_0391 初版夹带 `UPDATE fin_account SET state='closed'` 对齐
Exness 退役，landpipe verify 即红：归户触发器 closed 档落
`<venue>:legacy`、FundCcy/recon_acct/rebase 活跃集（state='active'
过滤）掉册——ledger 5 测+mt5 1 测全红，且生产残余流水将改道
legacy 桶=超本票 blast radius。

**判据**：
- 资本退役只写 scope 行；账户封闭= `capscope.Retire` 操作员径
  （零引用核+roster 联动+ops_event 审计同事务）——禁迁移静默代办。
- 探针面同步收窄：fin_account active+scope retired/excluded/
  pending=合法分歧不报；只升「active 账户但 scope 缺席」=SSOT
  无覆盖隐式多源回潮。
- include_in_deployable_capital=scope 级资格开关：official
  managed deployable=本列∧O-99995 asset capital_class 相交，
  消费面不得把 scope true 当全资产 deployable（CTO 接口裁定）。
