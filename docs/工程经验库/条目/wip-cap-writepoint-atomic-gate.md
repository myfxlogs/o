---
id: wip-cap-writepoint-atomic-gate
title: 并发硬帽必须写点原子判定——签字旁路径同设防，先读再写=TOCTOU软闸
kind: pit
date: 2026-12-10
source: 工单O-99760（ticket_start WIP硬帽——公池广播一席多building靠CTO事后纠偏的结构性根修）
---

# 并发帽的两个死穴（O-99760 实证设计）

**坑形**：给「同席并行数≤N」这类并发约束加闸时，两个必错点：

1. **TOCTOU 软检查**：先 `SELECT COUNT(*)` 读数再 `UPDATE` 绑定——
   两席/两进程同刻通过读数检查后双双写入，帽形同虚设。
   ticket_start 原子领取径本来就有 `UPDATE...WHERE` 排他锚
   （2026-12-09 双席撞车实证），帽检必须**嵌进同一条 UPDATE 的
   WHERE**（BEGIN IMMEDIATE 写锁内条件写），不是另起事务先查后写。

2. **只闸正路不闸旁路**：帽设在 ticket_start 领取点，但
   seat_ticket.sh 直签 accepted/building 是合法旁路——公池预绑
   assignee 的 dispatched 票可绕开领取径直接签字占建位。
   帽必须在**每一个能写「占坑态」的写点**同设防，且判据 SQL
   同片禁漂移（两处各写一份必然漂移=第二个坑）。

**修法**（O-99760 落地形）：

- 领取点：`BEGIN IMMEDIATE; UPDATE tickets SET assignee=... WHERE
  ticket=? AND (assignee空∨=本席) AND (在建数<授权上限∨已持票重入)`
  ——changes()=0 分流：他席占位=撞车拒；本席帽满=WIP拒，
  拒签零写零通知。
- 签字点：双 INSERT（transitions+tickets upsert）改
  `INSERT...SELECT...WHERE <同帽判据>`——帽拒=双零行，
  `SELECT 'CAPOK|'||CASE WHEN <判据>` 回报，bash 侧见 CAPOK|0 拒签。
- 例外=CTO 书面授权表（wip_auth：seat/max_parallel/expires_at
  julianday/reason/ticket），帽检 `expires_at>julianday('now')`
  聚合 MAX——过期行自然不命中=自动失效零清理件。
- 「已持票重入」豁免必需：`state∈占坑态∧assignee=本席` 的票
  重跑开工径=幂等不占新位，否则帽满席连自家在建票都签不动。

**判别**：凡「先查条件再写状态」的并发闸都要问——检查和写入是否
在同一原子边界内？凡新增签字/状态写径，都要问——既有帽闸覆盖
这条径吗？旁路不设防=帽是建议不是约束。

**推广**：sqlite 单写者模型下，条件 UPDATE/条件 INSERT...SELECT
WHERE 是唯一免锁帽原语；`.timeout`+`.bail on`+BEGIN IMMEDIATE
是事务壳标配。授权例外一律「行级过期戳+聚合上限」，禁布尔旗标
（旗标无上限语义=授权形同虚设）。
