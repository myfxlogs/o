---
schema_version: 2
id: esc-triage-bucket-blindness
kind: pitfall
risk: high
status: verified
keywords: [ops_esc, 升件, 候票, 观测, esc_pending, 三桶, 分诊, event字面量, esc缺, 假火, deploy_watch, land_queue]
scope: [scripts/deploy_watch.sh, scripts/land_queue.sh, scripts/ops_relay.sh, migrations/fin_0380_esc_triage.sql]
summary: ops_esc() 写径经 ops_triage_event 分诊落「升件/候票/观测」三桶后，凡 SQL 字面量 event='升件' 的读侧（pending判/去重/审计/relay）对候票/观测桶结构性失明——esc_pending 漏计→deploy_esc_missing 假火（#99259 实证）；写侧直插 '升件' 绕分诊→桶错投+双写径 dedup 互盲（O-99800 根修）
---

## 坑形

`ops_esc()`（fin_0228 库内函件）写 ops_event 时 event 列不再恒
`'升件'`——`ops_triage_event(cls,scp,note)` 按词面分诊：
业主/资金词→`升件`，hunger/演习词→`观测`，**其余全落 `候票`**。
部署类机判件（deploy_diverged/landq_conflict/oci_arm_*）几乎全部
落 `候票` 桶。

凡读侧 SQL 写死 `event='升件'` 即对三分之二桶失明：

- **pending 判**（esc_pending/去重计数）：漏计候票/观测在案行
  → 同 scope 重复升件或反向「无未销行」假象；
- **态/实自审**（deploy_esc_missing）：心跳态判毕而「升件」桶
  查无行 → 误判主写径断补火——#99258 diverged 落 `候票`、
  #99259 esc_missing 随即假火、#99260 心跳载「diverged esc缺」
  三连实证；
- **relay**（ops_relay owner 屏）：deploy_* scope 过滤
  `event='升件'` → 部署升件永不relay上屏；
- **写侧直插**：land_queue esc() 原 `INSERT ... '升件'` 绕
  分诊——行落错桶（机判件占业主桶）且与 ops_esc 径同 scope
  dedup 互盲可双发。

## 修法（O-99800 已落）

- 读侧谓词一律 `event IN ('升件','候票','观测')`（deploy_watch
  esc_pending、land_queue esc() 预检+landq_starved 双查、
  ops_relay deploy scope 面）；
- 写侧一律走 `ops_esc()` 函件（deploy_watch esc() 同式：
  scope 级未销预检保留 + 函件分诊/去重/cooldown/budget 闸
  全继承），禁直插 event 字面量；
- 桩测同步：psql 桩 SQL 词面模式须含 IN 三桶形才应答，
  旧 `event='升件'` 单模式桩对新 SQL 落空=假绿温床。

## 判读纪律

- 「升件」在 ops_event 语境=**分诊后桶名**非写径事件名——
  grep `event='升件'` 前先问「这桶是不是唯一落点」；
- 分诊规则改动（fin_0380 后续版）时，全部 IN 三桶读侧
  无需改——桶集封闭三值；新增第四桶才需全仓复审；
- 同型雷区：任何「查某 scope 是否已有未销告警」的 SQL
  都要按三桶写，别只看 event='升件' 字面量。
