---
id: deploy-gate-stage-whitelist-landed-race
title: 票态负闸白名单必须按管道步分立——landed=已合待署是 deploy 步正态，簿记转录先于闸读的竞态输家被自锁（O-100010 f843e4c4 实证）
kind: pit
date: 2026-12-10
source: 工单O-100012（O-100010 merge=f843e4c4 已在 master，landpipe deploy 步被票态负闸拦——簿记转录 tickets.db state=landed 先于 deploy 闸读，白名单仅 closed|reviewing 把「已合待署」正确态当负态拒；对照 O-100008/100009 纯竞态运气胜出）
---

# deploy 步复用消化白名单=自锁（O-100012）

O-100002 立的票态负闸 `lp_state_gate` 白名单=`closed|reviewing`
（待消化态）——bind 后/push 前/deploy 前三处复核共用。语义正确
面=「消化链只消化待审票」；**错误面=deploy 步复用同一白名单**：
landpipe 簿记步会把 tickets.db 转录为 `landed`（已合待署），
若转录先于 deploy 闸读（毫秒级竞态），deploy 步把「正是本步
存在意义的态」当负态拒——merge 已在 master 而部署被拦，
verdict=landed deploy=fail，码面滞留待人工。

## 修法形态（landpipe.sh 落地版）

`lp_deploy_gate` deploy 步专用闸：白名单=`closed|reviewing|
landed|deployed`（消化/簿记/已署正态全放）；
`dispatched|accepted|building`=返工负态、`rejected|dropped`=
裁定负态、态不可读=fail-closed 照拒。bind/push 前闸仍走
`lp_state_gate`（closed|reviewing——防消化本意不动）。

## 判据沉淀

- **多步管道的状态白名单必须按步分立**——同一权威态在不同步
  语义不同：`landed` 对「是否消化」是负态（已消化勿重跑），
  对「是否部署」是正态（合了就该署）。复用上游步的白名单到
  下游步=把下游步的合法输入判成非法。
- **簿记转录与闸读存在毫秒级竞态窗**——「簿记写 landed」与
  「deploy 闸读 state」无顺序保证；设计闸时要枚举该步可达的
  全部合法前态（含上一步刚写入的态），不是只想「正常应该是
  什么态」。
- fail-closed 原则不变：白名单外（含不可读/无票行）照拒——
  放宽的是合法态集，收紧语义零放松。
