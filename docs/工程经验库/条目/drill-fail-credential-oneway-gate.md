---
schema_version: 2
id: drill-fail-credential-oneway-gate
kind: pitfall
risk: high
status: verified
keywords: [fin_exec_drill, drillfeed, simdrill, "verdict=fail", 闸拒, death_gradient, probe-live, 凭据未落, 机械败, O-97417, audit_lifecycle_drill_fail_oneway]
scope: [internal/portfolio/lifecycle/drillfeed.go, internal/trading/simdrill, fin_exec_drill, probe毕业链]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 演习凭据双缺=fail凭据窗内永封候选+单钻闸拒error无凭据——probe策略30min机械败空转、live断流；修法=fail仅冷却期封门(默认24h可配)+闸拒与matrix同语义落verdict=fail
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [exec_drill, probe毕业, 演习凭据]
evidence_refs:
  - type: ticket
    ref: O-97417
  - type: doc
    ref: ops_event#91461
  - type: doc
    ref: internal/trading/simdrill/drill.go
---

## 事实/症状

fin_strategy#288659/#288755 state=probe 且 fin_exec_drill 零行；o-core 日志两策略每 30min「演习开仓被闸拒（death_gradient）凭据未落——30m0s 后重试」机械败循环，live=0 断流 4.1d+。

## 根因或策略解释

两径同缺（审计#91461 实证）：
1. `drillFeedCandidates` 窗内 `NOT EXISTS` 任何 fin_exec_drill 行——fail 凭据落案即永不重钻（终态黑洞）；
2. 单钻 `Drill.Run` 三径（legged/dir/cfd）`Gate.Check` 拒径 `return error`——凭据未落走机械败重试；matrix 径同事件落 `verdict=fail` 凭据——**两径语义分裂**。

闸拒（death_gradient 等风控判据）是策略/环境事实非机械败——凭据必须落账供毕业闸 fail-closed 消费；但 fail 也非策略证伪，不可终身封门。

## 处置

- `drillFeedCandidates`：pass/非fail 凭据窗内封门照旧（毕业/免重钻）；fail 凭据仅 `ts >= now()-cooldown` 封门，过期放行重钻。冷却=`lifecycle.drill_fail_cooldown_h`（小时，缺省 24，valdomain 已册）。
- 单钻三径闸拒：`res.Verdict="fail"; res.Detail="演习开仓被闸拒（"+dec.Reason+"）"` → `writeDrill` 落 fin_exec_drill——与 matrix_exec.go:119-124 同事件语义（升件抑音同律）。机械败（读库/装配/执行面不可用）仍 error 无凭据。
- death_gradient 等闸语义零放宽——拒照拒，只修「拒了不留凭据/凭据终身封门」。

## 证据

- check: `go test -run TestDrillFeedCandidates`——pass/fail/陈fail(25h>24h冷却)/窗外陈凭据四案判据全对
- check: `go test -run TestDrillGateRejectFailCredential`——单钻闸拒 verdict=fail+detail 载拒词，err=nil
- ref: O-97417 commit（fix/o97417-drillgate）

## 反证条件

- check: 生产部署后 #288659/#288755 仍现「机械败（凭据未落——30m0s 后重试）」同因循环
- falsifies_when: 闸拒径仍 error 无凭据，或 fail 凭据仍终身封门（冷却键失效）

## 适用边界

OKX 单钻三径+双腿径全覆（legged/dir/cfd；grid/dcd 无 Gate.Check 面）。matrix 径本已正确未动。冷却语义=「fail 后 N 小时内不重钻」，N 由 config 键承载非硬编码。

## 伴生量表（T-0332 强制）

- gauge_name: drill_gate_reject_spin
- class: 谱系待归
- query: SELECT count(*) FROM ops_event WHERE note LIKE '%演习开仓被闸拒%' AND note LIKE '%凭据未落%' AND ts>now()-interval '24 hours'
- threshold: 0（复发=修复未部署或语义回退实证）
