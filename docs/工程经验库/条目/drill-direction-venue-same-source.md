---
schema_version: 2
id: drill-direction-venue-same-source
kind: pitfall
risk: high
status: verified
keywords: [fin_exec_drill, simdrill, excell, 提案占用, venuepair, direction, "ORDER BY id DESC", audit-1207, O-71010, 凭据证错腿]
scope: [internal/trading/simdrill, internal/platform/excell, fin_strategy, fin_proposal, fin_opp_template, 演习凭据]
mech: [mech#名册盲]
immune_layer: [机制防呆]
summary: 演习凭据/提案占用格坐标必须与被判对象本体同源——direction 按 strategyRef 本行取（禁同 inst+template 最新行偷换）、proposal venue 按 fin_opp_template.venue 归一（禁 venue='' 落 okx 缺省）；异向并存/mt5 族提案时凭据会证错腿、矩阵钻错坐标
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [exec_drill, 演习凭据, 提案占用, 占用格坐标]
evidence_refs:
  - type: ticket
    ref: O-71010
  - type: doc
    ref: audit/1207-simdrill@7ebfadfbfbbf9da67c15f7806a5654d16b648032
  - type: doc
    ref: internal/trading/simdrill/drill.go
  - type: doc
    ref: internal/platform/excell/excell.go
---

## 事实/症状

audit/1207-simdrill 孤儿支两枚 RED 锚在 master 实码复核仍红：

1. **方向偷换**：`runDirDrill`/`runCFDDrill` 各自回查
   `SELECT direction FROM fin_strategy WHERE inst_id=$1 AND template_ref=$2
   ORDER BY id DESC LIMIT 1`——同 inst+template 的更新异向行（多 probe/paper
   并存合法）会把 long_perp 目标策略演成 sell 腿，凭据证明的是别人的腿。
2. **venue 错落**：excell Enumerate ② 提案占用 `Normalize(tmpl,"",dir)`
   venue 恒空→缺省 'okx'——mt5/CFD 族提案（fin_opp_template.venue='mt5'）
   占用格落 okx 坐标，admitProposals 却按 `COALESCE(t.venue,'okx')` 开 mt5 户——
   演习矩阵钻的是未来策略不会用的坐标，真 mt5 格仍缺凭据。

## 根因或策略解释

同源律违例两处同构：**「按键查最新行/缺省值」代替「按被判对象本体取真相」**。

- 方向：`Drill.Run(strategyRef)` 已读到本行 `fin_strategy` 行，却把 direction
  留给子径按 (inst,template) 键回查——键不是身份，并存异向行下 `ORDER BY id
  DESC` 稳定命中错误行（名册盲：看得见全名册，看不见目标是谁）。
- venue：`fin_proposal` 无 venue 列，真相在 `fin_opp_template.venue`；占用径
  没 JOIN 模板表直接喂空串，靠 Normalize 缺省兜底——缺省值是「最常见」不是
  「正确」，admission 同源键 `COALESCE(t.venue,'okx')` 在
  `internal/portfolio/lifecycle/run.go` admitProposals 在案可对拍。

凭据语义后果：fin_exec_drill 的 pass/fail 是毕业闸消费的裁判输入——证错腿
=闸对错误事实 fail-closed 判死/放行，比不演习更糟（不演习只是没凭据）。

## 处置

- `drill.go Run`：型事实 SELECT 增 `COALESCE(direction,'short_perp')`，
  direction 随 inst/notional/templateRef 一并带出；`runDirDrill`/
  `runCFDDrill` 签名改收 direction 参、自查 SQL 整段删除。
  DCD/grid 径不消费 direction（中性腿/网格无向）不动。
- `excell.go Enumerate` ②：`LEFT JOIN fin_opp_template t ON t.template=e.template`，
  select `COALESCE(t.venue,'okx')`，`Normalize(tmpl,venue,dir)`——与
  admitProposals 同 JOIN 同 COALESCE 同归一函数三同源。
- RED 锚毕业常规测试（ban：禁 AUDIT_RED skip 尸体原样合）：
  - `drill_own_direction_test.go`：long 目标+更新 short 行→buy；
    short 目标+更新 long 行→sell（双向对称）。
  - `excell_proposal_venue_test.go`：mt5 模板提案占 `venuepair=mt5` 格、
    okx 格缺席。

## 判读要点

- 查「演习证的是不是目标策略的腿」：看凭据行的 direction/venue 键是否取自
  **strategyRef 本行/fin_opp_template**，凡见 `WHERE inst_id=? AND
  template_ref=? ORDER BY id DESC` 或 `Normalize(...,"",...)` 喂空 venue 即疑。
- 凡「键查询最新行」模式在并存合法数据下必偷换——多行同键不是脏数据是常态。
- 同源修法范式：上游读一次真相随行下传，子径禁回查——比补 WHERE 条件可靠
  （条件会漏：state/venue 过滤各说各话）。
