---
schema_version: 2
id: ticketdesk-balance-root-fix
kind: pitfall
risk: high
status: verified
keywords: [ops_ticket_desk, tier, 观察池, 认领死线, 裁决队列, dispatchable,
  capacity, claim_ticket, venue_inst_new, 洪峰, O-70270, 产出外部性, 混居, 悬空态]
scope: [工单面, 票桌视图, 派发道, 探测产出, 认领互斥]
summary: 票桌积压根因=产出外部性（产票零成本消化成本全压施工端）+
  混居（观察/方向/作业一桌同死法）+悬空态（接票无死线无回收）——
  非 regime 病；根修=硬容量竞价上桌+观察池解耦+认领死线回收+
  方向票裁决归位四件（fin_0346）
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: doc
    ref: migrations/fin_0346_ticketdesk_balance.sql
  - type: doc
    ref: internal/portfolio/hunger/desklife_balance.go
  - type: doc
    ref: internal/portfolio/hunger/desklife_balance_test.go
  - type: doc
    ref: scripts/claim_ticket.sh
---

# 票桌产销平衡——积压三因非 regime 病（O-70270/fin_0346）

## 病灶/事实

业主令 2026-12-06② 钦定「少而精」竞价上桌制。取证判定：regime
选择（开不开闸）是假问题——机器时代实证照样积压照样内耗
（worker 僵尸票/半成品夜清/复火簇 185 烧/队列烂票/venue 普查单批
84 件洪峰）。真因四件缺一即复发：

1. **产出外部性**——探测/普查产票零成本，消化成本全压施工端
   （公地悲剧形：venue_inst_new 普查洪峰单批 84 件直上作业桌）。
2. **混居**——观察/方向/作业票一桌同死法：方向票（337 天无主任
   挂 O-25275 实证形）占 workable 位、普查票挤 dispatch 名额、
   三类票共用一套销/挂/衰减语义互相污染。
3. **施工悬空态**——接票无死线无回收：会话死=票僵尸；且
   claim_ticket 接票行 act 恒 NULL（O-53498 claim 面失明实证，
   97 行/14d）——视图 claimed 列对接票径结构性失明。
4. **无「不做」智慧**——发现即立票，无克制/无升格门槛。

## 根因/机理

`ops_ticket_desk` 旧形：workable=不闭∧不claim∧非capacity挂起
（无层级概念）→dispatchable=workable∧证=∧rank≤wip_limit(20 软窗)
——容量是软排序非硬约束，任何票都能挤上桌；claim 判据=固定 2h
租约+会话收口配对（接票径 act=NULL 永不命中→接票票恒
claimed=false=接票即放  bod入双干险）；方向/止血 tkind 无
裁决队列归宿只能混居。

## 处置（fin_0346 四件全谱）

- **件1 硬容量+竞价**：`ticket_desk.capacity`（缺省8）硬顶替
  wip_limit 软窗；dispatchable=workable∧(rank≤cap∨level=1 P1
  保命豁免竞价仍占容量位)；rank 序=级/期限/id 不变；落选票
  `in_pool=true` 候位不丢。
- **件2 观察池解耦**：tier 三层——'pool'（sem.pool∨note 前缀
  池/∧未升格；ops_ticket_pool_gate 触发器自动判：note 引
  升件#N 且 esc_class∈ticket_desk.pool_esc_classes 缺省
  venue_inst_new/venue_inst_newclass）/'adjudication'/'desk'；
  workable 收窄 tier='desk'；池无承诺语义不派发不占名额；
  升格=promote act（处置「工单#N 升格作业票」）翻回 desk 免证
  入 w——升格本身=承诺凭据。
- **件3 施工死线**：claimed 死线化=认领期限=Nh note∥
  sem.claim_ttl_h∥ticket_desk.claim_ttl_hours∥8h 逐 claim
  死线（接票 act='claim' 补盲 rel=[接票:O-N]）；claim_until
  列暴露；desklife deskClaimReclaim 逾期落「认领死线逾期回收」
  簿记行（claim#锚去重）；**claim_ticket.sh 互斥窗同步改读
  同键**——窗>死线=票已回桌仍 already_claimed=派而不可领
  悬空死循环（24h 旧窗对 8h 死线实证缺口根修）。
- **件4 裁决归位**：tkind∈{方向,止血}∧未升格→tier='adjudication'
  ∧rulable∧¬workable；adj_deadline=last_active+adj_ttl_days
  （缺省7d）∧adj_owner 明载（业主会话|目标发起器官）；
  deskAdjOverdue 逾期→adj_overdue 升件 24h 窗；裁决三径=
  升格作业票/销/处置展期；dispatch_self early:direction_ticket
  改钉 tier（原 workable 谓词结构性失明根修）。

消费面配套收窄（tier='desk' 补门）：desklife premise/decay/
mechcol 三扫、dispatch.sh nullcert/overdue 指标、statecard
OPEN_T（tier<>'pool'）、dispatch/dispatch_worker/batchdesk
消费谓词放宽 `tkind='工单' OR promoted`（升格票免 tkind 钉）。
交付实据销/落定销票两径**保持全谱**——正据销对池票同样正确
（池票被手工干完有回执=照销无争议）。

禁条款照验：无容量闸反压（落选票 in_pool 候位可捞非丢）、
无粗暴超龄即死（死线=认领绑定非票龄即杀）、探测环未删
（产出仍在，落点改池）。

## 证据

- check: `go test ./internal/portfolio/hunger/ -run TestTicketDesk -count=1`
- result: 3/3 绿——洪峰桩三断言（12 证票>cap8：dispatchable=8∧
  rank 1..12 连续∧落选 in_pool；12 普查引用票全 tier='pool'∧
  ¬workable∧in_pool；池票 promote→tier='desk'∧入 w 候 rank）+
  认领死线三态（期限=1h 票龄 2h 回桌/接票 9h>8h 缺省回桌/
  新鲜接票 claimed）+裁决队列（方向/止血 tier=adjudication∧
  adj_deadline≈filed+7d∧adj_overdue 升件去重）
- ref: migrations/fin_0346_ticketdesk_balance.sql（view 重构+
  pool_gate+act_parse 三件+种子）；scripts/claim_ticket_test.sh
  16/16 绿（死线窗对齐后互斥语义不变）

## 反证条件

- falsifies_when: 洪峰桩断言任一败（桌超容量/池票入 workable/
  rank 不连续）；或池票升格后不入 w 候 rank；或认领死线逾期
  票 claimed 仍 true；或 adj_deadline 逾期不升件/重复升件。
- 观察面：dispatchable 峰值>capacity 实证=硬顶失效回潮。

## 适用边界

- tier/pool 判定只对 event='工单' 行生效（pool_gate WHEN 子句
  同）；sem 显式携 pool 键=写者意图恒赢（pool=false 强制上桌
  豁免在案）。
- birth_gate 先于 pool_gate（触发器序字母序）——同锚判重先
  追行，pool_gate 只标不拦；普查洪峰实形=逐件独立升件锚。
- promoted 票免证=门槛（升格=承诺凭据）但仍占容量位+走 rank
  序——升格非插队非免容量。
- claim 互斥窗与视图死线同键同值——改 ticket_desk.claim_ttl_hours
  两侧自动同动；逐票 认领期限=Nh 只影响视图侧（互斥窗恒取
  缺省键——接票径不载逐票死线）。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：结构性根修件非运行阈值指标——验收锚
  =洪峰桩三断言+claim_ticket 互斥桩测+desklife_balance 桩测，
  非量表可测面；运行面观察=dispatchable 峰值≤capacity 抽查）
