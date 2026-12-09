---
schema_version: 2
id: machine-sign-stale-fact-row
kind: pitfall
risk: high
status: verified
keywords: [ticket_machine_sign, ops_event, transitions, 施工收口, 陈行, 轮次界, 推签, O-71030, O-70940, fail-closed]
scope: [tools/opstool/ticket_machine_sign.sh, /opt/o-research/bin, tickets.db, ops_event, cron推签]
mech: [mech#名册盲]
immune_layer: [机制防呆]
summary: 机器推签只认「事实行在时间窗内」不核轮次界——rejected→building 返工后旧收口/落地/merge 行仍在窗内，把返工票误推 closed/reviewing/landed；修法=事实行 epoch 必须严格晚于本票最近 dispatched|accepted|building|rejected 转移，bound 空 fail-closed 不推
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [票机推签, 返工轮次, ops_event事实行]
evidence_refs:
  - type: ticket
    ref: O-71030
  - type: doc
    ref: ops_event transitions#281-283（O-70940 building→machine closed 误推实证）
  - type: doc
    ref: tools/opstool/ticket_machine_sign.sh
---

## 事实/症状

O-70940 被 Land 驳回返工：Dev 10:39:39 签 building（transitions#281），
10:40:05 `ticket_machine_sign.sh` cron 又把票推 closed（#283）——它扫
48h 内任意 `施工收口` ops_event，不区分该收口属上一施工轮次还本轮。
同类向量存在于 reviewing（24h 落地行）与 landed（近 300 条 merge 行）
两路推签。

## 根因或策略解释

「事实行存在」≠「事实属本轮」。ops_event/transitions/git log 全是
append-only——历史行永存，时间窗（48h/24h/300 行）只是把陈行也圈进来。
状态机语义里 rejected/重新 building 是**轮次边界**：边界前的事实行
证明的是上一轮的交卷/落地/合并，对本轮零证明力。机器把「窗内有行」
当「本轮已交卷」=名册盲（看得见行集合，看不见行属于哪轮）。

## 处置

`round_fresh <ticket> <event_epoch>` 轮次界闸：事实行 epoch 必须严格
晚于 `MAX(transitions.ts)` where state∈
(dispatched|accepted|building|rejected)——即最近一次轮次起点签字。
- ⓪ closed 推签：ops_event 收口行取 `MAX(EXTRACT(EPOCH))` 逐票判；
- -1 reviewing 推签：落地行同判；
- ① landed 补签：merge 行 `%ct` commit ts 同判；
- bound 空（无从证本轮）= fail-closed 不推——宁可漏推等人工，不可误推。
- ② deployed 不修：候选集已限 state='landed'，sha 取最新 transition
  +祖先链实证，无陈行向量（O-71030 审查结论在案）。

桩测 `tools/opstool/ticket_machine_sign_test.sh` 8 案全绿
（O_MS_* 缝注入零真机副作用）：陈收口/陈落地/陈merge/零界四案拒推，
对应新行三案照推——红绿对照在案。

## 判读要点

- 任何「扫事实行→推状态」的机器件都要问：**行属于哪一轮？** append-only
  账本里陈行永存，时间窗不构成轮次证明。
- 轮次界判据=状态机边界集（rejected/重新 dispatched·accepted·building
  的最大 ts），不是「最近一条同类事件」——后者会被本轮新行自己满足，
  形成自证循环。
- fail-closed 方向：证不出本轮归属宁可不推——推签是补账不是决策，
  漏推有人工/下拍兜底，误推污染台账要人工清洗。
