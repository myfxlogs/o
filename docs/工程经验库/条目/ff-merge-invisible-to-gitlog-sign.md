---
schema_version: 2
id: ff-merge-invisible-to-gitlog-sign
kind: pitfall
risk: high
status: verified
keywords: [landpipe, ff合并, fast-forward, machine_sign, ticket_machine_sign, verdict=landed, ops_event, merge commit, 题串判, 结构性永盲, reviewing卡死]
scope: [tools/opstool/ticket_machine_sign.sh, scripts/landpipe.sh]
summary: "landpipe ff 合 master 时 remote_master=支尖（单父无 merge commit），git log 题串「merge: landpipe O-*」判 landed 结构性永盲——O-99840 实证#101376 verdict=landed 在案 tickets.db 停 reviewing 13min 需人工补签；机器签字证据源必须=权威 ops_event 行+sha 祖先链拓扑实证，非 commit 题串"
---

## 坑形

`ticket_machine_sign.sh` ①landed 补签段扫 `git log origin/master
-300` 的 commit subject，匹配 `merge: landpipe O-*`/`*landpipe O-*`
提取票号推签。该判据隐含假设：**每次落地必产 merge commit**。

landpipe 落地有两态：
- **non-ff**：master 前进致 ff 断→`merge --no-ff` 产机械同步
  merge commit（题串含 `merge: landpipe O-*`）→ git log 径可见；
- **ff**：master 未前进→远端 ff 至支尖，支尖=单父普通 commit，
  题串是 `[域:O-XXXXX …]` 施工题——**无任何 landpipe 串** →
  git log 径结构性永盲。

O-99840 实证：verdict=landed merge=d259b412… deploy=ok
（ops_event #101376）落账，d259b412∈origin/master 拓扑实锤，
但 tickets.db 停 `reviewing` 13 分钟——签字链只认题串不认事实。

## 修法（O-99850）

权威径前置：ops_event `event='落地' AND ticket LIKE 'O-%' AND
note LIKE '%verdict=landed%'` DISTINCT ON ticket 取最新行——
verdict 行由 landpipe 落成终态无条件写（只在 ls-remote 实证后，
物理不可能假账）；merge sha 抽 `merge=<40hex>` 后
`git merge-base --is-ancestor <sha> origin/master` 拓扑实证
（ff 支尖/merge commit 同律覆盖，且证伪"verdict 在案但 sha 未上
master"的撕裂态）；round_fresh 轮次界+终态跳签原样保留。

票号归属=ticket **列**非 note substring——note 内嵌票号与列
不一致时列权威（防叙事引用误归/幽灵票）。

原 git-log 径降级为兜底：verdict 写败而 merge 已落的边角仍由
题串径接住——双源并集非双写分叉（同签同守卫，终态检查天然去重）。

train 列车道（land_queue）不产 verdict 行、列车 merge 题亦无
landpipe 串——本就不在 ① 收面，零回归。

## 判读要点

- **签字证据分级**：commit 题串=弱证据（可伪造/可缺失）；
  ops_event verdict+祖先链=强证据（机器写+拓扑实证）。凡"机器
  事件该自动签"的面，证据源优先账行事实，git 形态只是其中一种投影。
- **ff vs merge 是落地形态二态**：任何依赖"合并必有 merge commit"
  的下游判据（签字/审计/对拍）在 ff 态结构性失明——设计时先问
  "证据在 ff 下还活着吗"。
- deployed 补签段（②）不受影响：它吃 transitions.sha 祖先链，
  与 landed 证据源无关——① 修好后 ff 票自然续流 deployed。
