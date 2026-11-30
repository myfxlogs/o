---
schema_version: 2
id: drill-gate-liveness-reject-escalation-tax
kind: pitfall
risk: low
status: verified
keywords: [simdrill, 执行径演习, death_gradient, 死刑梯度, 闸活性, 升件抑音, 注意力税, O-49891]
scope: [internal/trading/simdrill, internal/risk, 矩阵演习, 升件噪声]
summary: 死刑梯度 fac<1 期矩阵演习开仓被 death_gradient 拒=闸履职
  实证非病灶——逐格升件成注意力税；凭据照落 verdict=fail（毕业闸
  不豁免），拒词留 detail 事实行，只抑升件位。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49891
  - type: doc
    ref: internal/trading/simdrill/matrix.go
  - type: server_fact
    source: postgres
    query: "SELECT id,esc_class,esc_scope,note FROM ops_event WHERE esc_class='执行径演习' AND ts>now()-interval '24 hours'"
    observed_at: 2026-11-30T07:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

`lifecycle.death_factor`=0.1（死刑梯度触底档）期间，矩阵演习每格
开仓 `Gate.Check` 恒拒 `death_gradient`（tExp+notional >
maxExp×0.1——产线 open 同拒）。每格一张 `esc_class='执行径演习'`
升件：24h 实发 7 张（#49766-72），处置席逐件销=「闸履职实证」——
注意力税：真病灶信号被履职噪声稀释。

## 根因或策略解释

演习升件面把「闸拒」一律当病灶——但 `death_gradient` 拒词的语义
是**闸在干活**：fac<1 时拒因正是梯度收缩生效的直接证据，产线真
仓同被拒=无晋级需求，演习 fail 不构成新信息。其余拒词
（notional_cap/kill_switch/config 缺）才是演习面真病灶须升件。

## 处置

取舍=a（票面钦定，候选 b「expected_reject 不升」被否——丢拒词
实返活性实证）：`CellResult.GateReject` 载 dec.Reason 原词，
`Matrix.record()` 对 `death_gradient` 单词抑 `m.fail` 升件位，
fin_exec_drill 凭据照落 verdict=fail+detail 拒词在案——毕业闸
execDrillPass 消费面零豁免（真仓同被拒期本无晋级径，fail 语义
恒真）。kill_switch 等余拒词照旧升件。

## 证据

- commit O-49891（fix/49891-drill-death-quiet）
- internal/trading/simdrill/matrix.go gateLivenessReject+
  record() 抑音支；matrix_{exec,dirleg,cfdleg}.go GateReject 赋值
- internal/trading/simdrill/matrix_test.go
  TestMatrixDeathGradientQuiet（death_gradient 零升件+凭据在案
  +kill_switch 对照仍升）
- internal/risk/check.go:176-183（death_gradient 拒词产地）
- ops_event #49766-72（24h 7 发全销实证）

## 反证条件

若 death_gradient 拒因日后承载「梯度因子读败/配置坏」语义
（现行 fac 缺行/读败/越域=1.0 不产生此拒词——拒词只在 fac∈(0,1)
真收缩时发），抑音会盖真病灶——改拒词语义时本抑音集须同审。

## 适用边界

只管矩阵径（Matrix.record→fail 升件位）；单策略径 Drill.Run
闸拒走 error 返回 drillFeedWorker 日志面本无升件，不在本件。
三腿径（exec/dirleg/cfdleg）GateReject 直赋 dec.Reason；DCD 径
闸在 dcdexec.Open 内（「闸拒： <reason>」error 前缀穿透回填）；
grid 演习格无 Gate.Check 开仓径（仿真引擎直跑），不在拒词面。
