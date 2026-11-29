---
schema_version: 2
id: ops-event-act-field-selfcheck
group: 工程
kind: convention
risk: low
status: verified
keywords: ["ops_event", "event字段", "seat字段", "销件", "幻票", "工单#", "语义层", "act"]
scope: [ops_event, 处置席, 唤知席, 工单簿记]
summary: 写销件/处置行前 event/seat 字段自检——销件散文误落 event='工单' 会被语义层当新票立案产幻票族（rel 解析+desk 视图全吃）；event='处置' 才进 act 解析，seat 须过 ops_event_sem_gate 白名单。
first_seen: 2026-11-29
last_verified: 2026-11-29
skills: []
evidence_refs:
  - type: server_fact
    ref: 工单#46790②——唤知席销件散文误落 event='工单' 致幻票族 7 行实证（ops_event id 46349/46394/46395/46399/46400/46401/46538，逐行销）
  - type: code
    ref: migrations/fin_0191_ops_event_act_table.sql——ops_act_parse 对 event='工单' 行产 act=NULL 但 rel 照解析，desk 视图 WHERE t.event='工单' 全量收为票
---

# ops_event 写面 event/seat 自检——销件散文勿落 event='工单'

## 坑形

唤知席写销票/验收记行时把整段散文塞进 `event='工单'` 字段——
语义层（fin_0191 act 触发器 + ops_ticket_desk 视图）把
`event='工单'` 的 ops_event 行**一律当新票立案**：rel 照解析、
desk 行照出、dispatchable 照算。结果=销件记注变幻票——
2026-11-29 单日 7 行实证（#46349/#46394/#46395/#46399/
#46400/#46401/#46538，逐行销）。

## 机理

`ops_event` 是 append-only 事实账，`event` 字段是语义层的
分拣键不是散文容器：

- `event='工单'` → desk 视图 `WHERE t.event='工单'` 收为票，
  act 触发器照跑（act 多为 NULL 但 rel/level 仍解析）；
- `event='处置'` → 进 act 解析（close/suspend/resume/receipt/
  note/continue），rel=note 首个「工单#N」引证；
- seat×event 合法性过 `ops_event_sem_gate`（fin_0154 矩阵）——
  seat 写错=拒写 P0001，event 写错=收但语义错（幻票族正是
  后者：gate 放行、语义层误收）。

## 约定（写面自检三问）

落任何 ops_event 行前：

1. **event 是不是我想的那类？** 销票/验收/记注=`处置`；
   立案=`工单`；升件探针自写。散文记注**绝不**落 `工单`。
2. **seat×event 过 gate？** seat 取合法枚举（处置席/施工席/
   唤知席/探测席/DEPLOY…），矩阵外组合=拒写，别试。
3. **note 首引证是目标票？** act.rel=note 里**首个**
   「工单#N」——要对谁 act，谁必须排第一；散文引证其他票
   放后面（参照 ticket-scope-suppress-key-mismatch /
   esc-suppress-citation-desync 票#46780 的 rel 语义）。

## 判词

幻票族根=写面字段自检缺位非语义层错——语义层按契收
`event='工单'` 行没毛病。约定件=本条目；码面已由
工单#46780 把票态判据收编 act 同源，写面自检是剩余
人工环节的免疫件。
