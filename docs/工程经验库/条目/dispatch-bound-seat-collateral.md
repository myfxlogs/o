---
schema_version: 2
id: dispatch-bound-seat-collateral
kind: pitfall
risk: high
status: verified
keywords: [ticket_dispatch, 公池, assignee, 空载, 滞留, 负载失衡, ticket_done, ticket_next, nudge_watch, WIP, O-99998, O-100004]
scope: [票据派单, 完工递单, 催办哨, 席位负载均衡]
summary: 派单强制绑席+完工钩未接线+空载-滞留无报警三断链——O-99998 绑 Dev2 签字后 6h 零施工、Dev 空载 4.5h 无人察觉，终由业主肉眼发现。凡「签字≠开工」「绑席≠有人干」的票据系统必须机械实现三件：公池派单形（assignee=NULL 广播先取先得）、完工钩显式接线（败留可观测错误）、空载-滞留并存拍（升 CTO 三选一裁决、超时升 COS、裁定痕压制不轰炸）。
first_seen: 2026-12-10
last_verified: 2026-12-10
---

# 绑席陪葬：签字不等于开工（O-99998 实证 → O-100004 根修）

## 案情（编制§16 实证锚）

- 06:27Z CTO 派 O-99998 时双席均忙——`ticket_dispatch.sh` 强制
  `assignee=<席>` 结构性绑席，只能派 Dev2。
- Dev2 14:27 签 accepted+building 后**零施工 6h**（无 worktree/无
  commit）——签字是承诺不是事实，状态机只见「building」不见「尸体」。
- 07:57Z Dev 完工空载——`ticket_done` 未接 `ticket_next`（§15 递单制
  名存实亡），公池无票可见，绑席票对递单系统隐形。
- 催办哨只催 assignee 本人（Dev2 被 O-99995 合法占满，催之无益）；
  CTO 两次处置均在原派单框架内打补丁，未问「另一席是否空着」。
- 终由业主肉眼发现——**结构盲区三处全在机制层，非人祸**。

## 根修三件（O-100004 落地形态）

1. **`ticket_dispatch.sh <票号> pool|公池 <标题>`**——assignee=NULL
   入册，`seat_ticket dispatched` 签 ASN 空→既有广播径自动发
   Dev+Dev2「先取先得」；重派 pool=显式释放回公池（ON CONFLICT 清绑）。
   原子领取闸（ticket_start UPDATE...WHERE）语义不动。
2. **`ticket_done.sh` ③完工递单钩**——收口主果落账后显式调
   `ticket_next.sh <席>`；`O_ST_SKIP_NEXT=1` 让位 seat_ticket 内建钩
   （machine 推签/手工 closed 旁路仍走内建钩，输出落
   `/tmp/ticket_next.log` 可观测）。钩败不吞收口主果（rc 仍 0）但
   stderr+NLOG 双留警——旧径 `>/dev/null 2>&1 &` 全静默是缺陷件。
3. **`ticket_nudge_watch.sh` 空载-滞留并存拍**（cron15min 尾段）：
   - 空载=本席无 dispatched/accepted/building 绑票（编制§16 三态口径）
     且最近签字龄≥30m（无签字史=满龄）；
   - 滞留=他席池席绑票 accepted>30m∨building>120m（dispatched 不算
     ——直派超时归面判责不误报）；
   - 升 CTO 一封含空载席+滞留集+三选一（改派/入池、wip_auth 并行
     授权带 ttl、带解禁时点延期）；episode 档 `$CD/lb_<席>`=
     `epoch|cos_sent|ruled`，30m 无台账裁定痕→升 COS 一次；
   - **裁定痕三式**（全在 tickets.db 可机判，零 PG 依赖）：涉票 CTO
     签字行∨wip_auth 涉票/涉席新行→ruled=1 压制本 episode 不轰炸；
     条件消解（席不空/滞留清/票态动）删档重计。

## 判据要点（复用防再造）

- 「空载时长」用**本席最近签字龄**作代理——签字=施工席唯一自报
  动作，closed 签≈完工时点，天然对齐「完工后空载」语义；别用
  ops_event（跨库重、写径杂）。
- 滞留龄=该票**最新转移行** ts（ORDER BY id DESC）——票「动了」
  即龄清零，正是「未动」的机器定义；别另造 last_active_at 列。
- episode 以**空载席**为键不以票为键——一席对多滞留票聚合一报，
  防票数×席数轰炸；裁定痕检测域=当拍滞留集（部分裁定只缩集不误判）。
- 机器只报警不改派——裁决归 CTO/COS 是禁区；台账裁定痕必须可
  机判（三式全落 tickets.db），ops_event 备查归人审不归机器判。

## 测试锚

`ticket_dispatch_test` 19 案（pool NULL/重派清绑/绑席不误清）、
`ticket_done_test` 10 案（SKIP 让位/钩败不吞+可观测）、
`ticket_nudge_watch_test` 30 案（并存升 CTO/COS 超时/双裁定痕压制/
直派不误报/空载不足阈不触发）。
