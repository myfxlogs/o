---
schema_version: 2
id: desk-scan-tkind-whitelist-non-ticket-rows
kind: pitfall
risk: medium
status: verified
keywords: [premise_dead, desklife, ops_ticket_desk, tkind, 非票行, 簿记行, 复火, O-49841]
scope: [internal/portfolio/hunger, ops_ticket_desk, 票桌探针]
summary: ops_ticket_desk 视图含 tkind≠'工单' 的簿记行（处置/销案
  anchor 行）——凡以 note 文本兜底扫 desk 行的探针径必须限
  tkind='工单' 票行（结构化锚径除外——premise/venue:锚自证票
  含无前缀真票），否则非票行 note 永驻引名（退役 template/
  venue=）被兜底扫描每周期复火成升件。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49841
  - type: doc
    ref: internal/portfolio/hunger/desklife_premise.go
  - type: server_fact
    source: postgres
    query: "SELECT tkind,count(*) FROM ops_ticket_desk WHERE closed IS NOT TRUE GROUP BY 1"
    observed_at: 2026-11-30T07:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

`deskPremiseDeath` 扫 `ops_ticket_desk` 全行只滤
closed/claimed/susp/rulable，未滤行种。desk 视图基表是
`ops_event event='工单'` 30d 窗——但「工单」事件不全是施工票：
唤知席销案簿记也以 event='工单' 落行（如 #46388「升件#43502 销——
premise实…」），其 note 前缀无 `工单/` → tkind=NULL，anchor 推导
命中「升件#」→ anchor_type='escalation'。

实证链：#46388 note 永驻引 `quarter_basis_long`（已退役
 template_ref）→ deskTokenRe 命中 retired 集 → premise_dead 升件
#46486→处置销→同位 #49804 再发——「销案行引名」使每周期复火，
处置席判「命中件=#46388处置行非工单」（升件#49804 销案 #49842）。

扫面实测（2026-11-30）：未滤行种时 premise 扫面 34 行中真票仅 9
行——19 行 tkind NULL + 5 行 '方向' + 1 行杂类全是簿记/方向件。

## 根因或策略解释

fin_0193 立 tkind 白名单口径（「滤口径=tkind='工单'白名单——非契约
型不上施工桌」），desk 视图的 dispatchable/dispatch_rank/w 子查询
都已带 `tkind='工单'`，唯独 desklife 系手写 SQL 各写各的 WHERE
漏带。视图行集≠票集——「event='工单'」只是事件类，tkind 才是
票型判据；扫面 SQL 把视图当票表用=把簿记行当票判前提。

## 处置

兜底径（note venue= 解析 + retired token 扫）限 `tkind='工单'` 票行
——deskTicketRow 增 tkind 列（COALESCE NULL→''），venue 名集收集
与兜底循环两处同闸。**锚径不受限**：premise/venue: 结构化锚自证
票，实证 #32815（「工单[venue=hyperliquid·达阈清单]」无前缀真票
tkind NULL）——WHERE 级 tkind 过滤会把它滤出锚径=误杀（首版
修法实测 TestDesklifePremiseVenueRejected 红拍退回）。真票
（含 anchor=escalation 的 #35486/#49841 类）tkind 恒='工单'，
兜底覆盖不损；escalation/manual/legacy 锚的非票簿记行全出局。

## 证据

- commit O-49841（fix/49841-premise-scan-filter）
- internal/portfolio/hunger/desklife_premise.go deskPremiseDeath
  WHERE + desklife_test.go TestDesklifePremiseSkipsNonTicketRows
  （非票行同名零升+真票对照仍升）
- migrations/fin_0193_ticket_kind.sql（tkind=note 前缀解析契）
- ops_event #46388/#49804/#49841/#49842（复火实证链）

## 反证条件

若日后出现「真工单票 note 不带 `工单/` 前缀且无 premise 锚」的
立案口径变更，兜底径 tkind 闸会把它滤出 note 扫——届时 tkind
解析契与立案契须同改（锚径不受本闸——结构化锚自证票天然豁免）。
同病灶姊妹面：`deskDecay`（陈腐衰减）WHERE 同样未滤行种——
非票行 deadline=ts+24h 缺省派生亦可中 desk_stale，票外露报未修。

## 适用边界

凡直读 `ops_ticket_desk` 的 Go SQL（不走 dispatchable/dispatch_
rank 投影列的）都要自查 tkind 过滤——ProbeDeskOrphan 已带
`tkind='工单'`（先例在案），deskDeliveredSweep/deskDecay 未带
（本票只修 premise 兜底径，余者按同法补或立案）。
