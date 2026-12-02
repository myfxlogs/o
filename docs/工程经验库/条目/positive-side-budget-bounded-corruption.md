---
schema_version: 2
id: positive-side-budget-bounded-corruption
kind: pitfall
risk: high
status: verified
keywords: [在途覆盖, acct_transfer, transit, fin_transit_intent, 源侧抑制, 逐笔闭环, 预算核销, bounded corruption, O-53707, O-53334, ledger_diff, 摆渡户]
scope: [internal/ledger, fin_cashflow, fin_risk_decision, md_account_events, 三桶镜像]
summary: 「目的户正侧预算覆盖」=bounded corruption——余额差本身不能区分真实到账与 MTM 噪声，源侧负差消耗开出的正侧预算会把无关噪声写成 acct_transfer 腿；根修形态=源侧临时抑制投影（不改 fin_cashflow）+fin_risk_decision.id 逐笔 intent 闭环，acct_transfer 永不复用作状态机
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: []
evidence_refs:
  - type: commit
    ref: 4dbf4869bc8aacfa50eec83907319946ff131498
  - type: file
    ref: internal/ledger/bucket_mirror_transit.go
  - type: file
    ref: migrations/fin_0306_transit_intent.sql
---

# 正侧预算覆盖=bounded corruption（O-53707 R4 根修案）

## 病灶链

O-53334 在途镜像（transit=true 腿+正负侧预算）生产事故：88 伪腿 gross$104/16min——无界预算让噪声当在途。R3「修」成预算核销化（证据Σamt−已记腿Σ|amount|），验收仍打回：**预算只解决「覆盖几次」，不解决「盖的是不是这笔钱」**。

审计反证一实证：earn_redeem=40 在飞（earn−40/funding+40），trading 仅 +3 MTM 噪声——源侧负差消耗 40 后正侧预算开 40，+3 噪声被核销成 transit 腿。**余额差无法区分到账与噪声，任何「差→腿」的正向推断都是 corruption 面**。

## 根修形态（R4 钦定）

1. **源侧临时抑制**：孤立源户负差不写 fin_cashflow 腿，只置 reconRow.suppressed 开告警抑制——差留账上，目的侧到位时跨户零和守恒镜腿自然双腿落账；
2. **逐笔 intent 闭环**：fin_transit_intent 表以 fin_risk_decision.id 为键（op/venue/ccy/amt/src_acct/dst_acct/initiated_at/deadline/src_settled/dst_settled/state）；登记面 fail-closed——op 不在窗表/缺 src/dst/账户解析不出/镜像域外一律不登记；
3. **完成腿双闸**：目的侧正差入账须 ①同拍守恒配对，或 ②open intent 目的户+源腿已结清+金额精确配对（±tol）——+3 噪声对 40 余量数学上不可能配对；
4. **stuck 重造**：逐笔 intent 到期未结清升件（note 携 intent id/decision id/金额/源目的/deadline/已结清额/缺失侧）+legacy transit 腿按 account_id 分组 occurred_at 业务龄>24h——禁 venue+ccy 净额互抵（+30/−30 异户独立滞留互不掩盖），禁入库 ts 作龄；
5. **日志节流**：守恒闸拒/抑制按 key+符号+金额带状态变更制（mirrorSig map）——同形态静默、变更落行、消解清扫。

## 判读词

- 「预算核销」类设计=把「量」管住了，「质」没管——核销凭据是同账户任意腿，跨 intent 可互借；
- 抑制≠豁免：suppressed 只影响告警显形不改账，intent 到期未闭环自动升件无人工续豁口；
- 并发同向 intent：单腿金额在 open 集内先到先得分配 cap 各自余量，一腿不得全额重复记入多 intent。
