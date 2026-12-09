---
schema_version: 2
id: ops-event-note-ticket-not-ownership
title: ops_event note 叙事票号≠归属键——关联查询须 ticket 列优先+他票排斥
kind: pitfall
risk: high
status: verified
keywords: [ops_event, landpipe, ticket关联, ASSOC, bind劫持, 施工收口, digest]
scope: [scripts/landpipe.sh, scripts/land_queue.sh, ops_event 关联面]
source: 工单O-70960（#97575 ticket=O-70930 叙事尾载 O-70870/O-70890，id 较新劫持 bind→#97611/#97613 无支名/sha 绑定败）
---

## 事实/症状

landpipe bind/land_queue landed/review_diag 关联查询用
`ticket 精确 ∨ note ~ 'O-<tid>' ∨ note ~ '工单#<tid>'` 平铺 OR +
`ORDER BY id DESC`——note 里的票号是**叙事引用**不是归属键。
收口叙事行（ticket 列明确属他票）尾载其他 O-xxxxx 字样，id
较新即整体劫持目标票的绑定：digest attempt 被烧、报
「无支名/sha 绑定回执行」。

## 根因或策略解释

显式键（ticket 列）与弱引用（note 自由文本）没有优先级/排斥
关系——SQL 层把两者同权 OR 后按 id 取新，等于让任何提到票号的
新行都能改写旧票归属。digest cand 的 tn COALESCE 虽 ticket 列
优先，但 ticket 值不匹配 `^(?:O-|工单#)?([0-9]+)$`（如 O-tidR
变体）时落回 note 链，同型漏口。

## 处置

O-70960 分层判据（landpipe lp:bind:assoc / land_queue assoc /
digest tn 三面同源）：

- 归属优先级：①ticket 列精确本票 > ②note 机读头
  （[施工收口:O-tid]/工单#tid）> ③note 自由文本 O-tid；
- 他票排斥闸：②③仅当
  `COALESCE(substring(ticket from '^(?:O-|工单#)?([0-9]+)'),'')
   IN ('',<tid>)`——ticket 列 O 号∈{无,本票}放行（空/非O形维度签
  self_state/工单/T-xxxx/同票变体 O-tidR），他票 O 号拒；
- digest tn：ticket 列 O 号提取去尾锚（O-tidR→本票号），非空
  O 形 ticket 不再落 note 链；
- 回归锚 scripts/landpipe_assoc_test.sh：TEMP ops_event 夹具
  四案（他票闸/legacy空ticket机读头/层级压id序/ticket权威tn），
  谓词段从 landpipe.sh sed 抽 eval 单源不镜像。

## 证据

- check: prod 新 bind 查询实测——70870→#97634、70890→#97635、
  70930→#97575 各归本票（旧径 70870/70890 被 #97575 劫持）
- check: landpipe_assoc_test 绿；旧语义模拟（guard=true+
  ORDER BY id DESC）案1红=复刻 #97575 劫持
- ref: commit fix/o70960-assoc；ops_event #97575/#97634/#97635

## 反证条件

- check: 若出现「ticket 列空但 note 属他票工作」的合法绑定需求
  （如跨票联动收口），他票闸会误拒——现行收口径 ticket 列恒
  带本票号，无此形态在案
- falsifies_when: 收口/回执写径出现 ticket 列留空且 note 载他票
  号的合法行

## 适用边界

- 仅 O 域票号关联（O-/工单#/裸数字形）；SELF-/AUD-/T- 等他域
  ticket 值不算「他票 O 号」——其 note 叙事仍可关联（域界）。
- 支名词/尖sha 关联键是另一维度（branch/sha 特异性高），本修
  只管票号维；review_ok_shas/lane 查询支名径未动。
