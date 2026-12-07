---
schema_version: 2
id: claim-face-dispatch-sync
kind: ops
risk: high
status: verified
keywords: [ops_ticket_desk, claimed, 接票, 认领, claim_ticket, 外派施工, act投影, ops_act_parse, claim面失明, check_claim_sync]
scope: [migrations/fin_0350_claim_face_sync.sql, scripts/check_claim_sync.sh, scripts/check_all.sh, scripts/claim_ticket.sh, ops_ticket_desk, ops_event_act]
summary: 票桌 claimed 面对外派施工径失明根因=act 投影词表缺外派契形+claim 单时点语义——接票→claim(fin_0346)+施工收口→receipt+claimed 双态臂(doing/receipt 实绩)根修，接票→claimed 同步链由 check_claim_sync 对拍闸机械执法
first_seen: 2026-12-01
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: doc
    ref: docs/工程经验库/条目/ticketdesk-balance-root-fix.md
  - type: commit
    ref: e402f2f13
---

## 事实/症状

工单#53498 实证：#51896/#53017/#53018（业主令 P1）外派施工全程
`ops_ticket_desk.claimed=f` 而 closed——claim 面是全公司唯一「在办」
信号面，失真殃及自我席判晾/唤知排程/stuck_esc探全部读端。

## 根因（三层叠加）

1. **act 词表缺外派契形**：`ops_act_parse` 只认 `认领`/`在办`/`处置`
   族——`接票`（claim_ticket.sh 机械闸唯一径，97行/14d）与 `施工收口`
   （外派完工回执，148行）全产 act=NULL，投影层直接失明
   （fin_0346 修接票，fin_0350 修施工收口）。
2. **claim 单时点语义**：claimed=「死线窗内有 claim act」——长会话
   claim 过期、会话收口退位（unit 配对排除）而工作仍在拍时照样失明。
3. **票号≠行 id 认知坑**：desk.id=工单 filing 行 ops_event.id，
   rel 提取各有锚（工单#N/\[接票:O-N\]/\[施工收口:O-N\]）——
   ticket='O-N' 列形刻意不解 rel（fin_0346 防爆半径律）。

## 处置（fin_0350 + 对拍闸）

- `施工收口`→`receipt`：rel 取 `[施工收口:O-N]`∥`：` 双冒号锚；
  receipt 喂 last_active 且令「最新 act=receipt 不可派」对外派
  完工段生效——顺手修「收口后票回 workable 二次派发」洞。
- claimed 增 arm2：claim 死线臂 ∪ `claim_ttl_hours` 窗内
  act∈{doing,receipt} 新鲜实绩——「有主=claim活∥在办实绩」双态，
  长会话/收口退位不再失明。
- `scripts/check_claim_sync.sh`（check_all 链）：有效接票
  （死线窗∧无同wt接票退∧票未闭）→ desk.claimed 必须=t，
  脱钩=闸红列犯；自武装探针（ops_act_parse 接票→claim 活体判据）
  ——fin_0346 未应用期 warn 跳过不误红，迁移永不到=闸永不执法可观测。

## 证据

- 桩测 `check_claim_sync_test.sh` 6/6（有效绿/失明红列犯/接票退/
  超窗/已闭/未武装 warn）。
- 迁移链实测：scratch 库全链应用毕，夹具票 claimed=t 端到端实证。
