---
id: capital-scope-implicit-multi-source
title: 资本范围无 SSOT——多册各自隐式解释致静默漏腿+负腿污染 NAV
kind: pit
date: 2026-12-10
source: O-99980（业主裁定 Exness 退役未标+Binance 负归属腿 BTC=-0.0687154467 污染机器 NAV 实证）
---

# 资本范围隐式多源（O-99980 根修实证）

**坑形**：资本「哪些账户算 O 的钱」没有单一机读权威——
`fin_account.state`、`fin_venue_roster.state`、venue 可读性、
业主口径四处各自解释。实证双症：①Exness 业主裁定退役，
`fin_account` 仍 active 而 roster 无配对——NAV 腿静默漏计
（读面少腿不报错）；②Binance 未裁定期间 `PartnerPayable`
归属腿应付>全额产**负 BTC 腿**直进机器 NAV（NAV=7913 vs
OKX+XM 实数 ~11278）。

**判别**：NAV/业绩与 venue 实数对不上且无升件——先查「腿集合
是否静默变动」（账户册/roster/凭据任一面漂移都能改腿集），
再查单腿符号（归属=全额−应付类折算应付>全额产负值须下限
或 scope 过滤）。

**修法（O-99980 落地形）**：`fin_capital_scope` canonical SSOT——
`lifecycle_state`(active/retired/excluded/pending)+`capital_role`+
`decision_role`+`include_in_nav/performance/deployable_capital`
三布尔钉死每 scope 计入口径；`fin_account`/`fin_venue_roster`
降 operational metadata。消费面统一 `capscope.Load/Resolve/
Included`——读败降级旧径+显「读件缺」行，未登记 scope
fail-closed 不计入。错标四面探针（账册 active↔scope 漂移/
scope 孤儿/roster↔scope 冲突/trade_allowed 无 roster）拍拍对拍。
退役=`capscope.Retire` 单事务（scope 态+账户 closed+venue 末活
口 roster disabled+ops_event 审计行，幂等重入报错）。

**推广**：凡「集合成员资格」影响金额聚合的域——成员判据必须
单源 SSOT+显式 include 布尔，禁止消费面各自 JOIN 推断；
「显式 excluded 行」与「静默消失」是两种诚实，快照四态明细
（active/retired/excluded/pending）禁止只给总额。
