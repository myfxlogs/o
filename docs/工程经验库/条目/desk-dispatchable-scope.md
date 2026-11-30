---
schema_version: 2
id: desk-dispatchable-scope
kind: pitfall
risk: medium
status: verified
keywords: [ops_ticket_desk, dispatchable, 证=, dispatch_rank, O-48093, 派发域]
scope: [工单面, 探针, 派发道, 票桌视图]
summary: ops_ticket_desk dispatchable=workable∧'证='∧末动≠receipt
  ∧rank≤wip_limit——派发域外票（manual锚/无证=）不入哨面；探针用
  WHERE dispatchable IS TRUE 视图谓词单源，禁重抄 workable。
date: 2026-11-30
source: 工单O-48093（dispatch-starve-probe 施工——派发超时哨域界实证）
---

# desk dispatchable 谓词边界——派发域≠workable 集

## 病灶形

`ops_ticket_desk`（fin_0255 定稿）`dispatchable` 是**派生列非存储列**：
`workable AND dispatch_rank <= wip_limit`，而 `dispatch_rank` 只对
窗口 `w` 内票赋值——`w` 谓词=`workable ∧ tkind='工单' ∧ note ~ '证='
∧ 末动 act<>'receipt'`。五层过滤层层收窄：

| 谓词 | 滤掉什么 |
|---|---|
| workable | closed/近2h已claim/非capacity挂起 |
| tkind='工单' | note 头 `xxx/` 前缀定类（'工单/'=工单类） |
| note~'证=' | 无证据锚的票不入自动派发 |
| 末动≠receipt | 收口回执已落=派发目标已达成 |
| rank≤wip_limit(默认20) | 背压排队=设计内非断供 |

## 实证

O-48093 本票 note 无 '证=' → dispatchable=NULL——**派发超时哨自身
恰是 manual 锚票**，owner fwd 直派不走自动派发径。若哨面取
`workable` 全集，manual 票龄超阈会被误报为「派发道断供」——把
owner 自管面错判成系统病灶。

## 判据

- 写派发侧探针/统计：`WHERE dispatchable IS TRUE`（视图谓词单源，
  禁在外层重抄 workable——谓词演进时双源漂移）。
- manual 锚票（sem->>'anchor_type'≠'legacy' 或无证=）的滞留归
  owner fwd 面+工单 deadline 自管，不归派发哨。
- 「票龄」口径=filed_ts（立案时刻）非 last_active——认领超时量的是
  「该被拣走却没被拣走」的等待，票自身活动不抵消派发断供。

## 对照

合并侧 `landq_starved`（scripts/land_queue.sh）哨的是**支**滞留；
派发侧 `dispatch_starved`（本哨）哨的是**票**滞留——两侧同名
「starved」不同对象集，引用时须带面限定词防混。
