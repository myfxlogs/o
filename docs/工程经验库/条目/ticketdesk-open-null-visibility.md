---
schema_version: 2
id: ticketdesk-open-null-visibility
description: ops_ticket_desk.closed NULL 失明+销判叙事误中+ticket_no 失明+落定事实面误收——O-99590 四根修
kind: pitfall
risk: high
status: verified
keywords: [ops_ticket_desk, closed-NULL, lateral, latest-of, ops_act_parse, 销判, ticket_no, 引证头锚, 落成自动销, desklife, land_queue, 列车入列, 落地败, O-99590]
scope: [migrations/fin_0387_ticketdesk_open_null.sql, internal/portfolio/hunger/desklife.go, internal/portfolio/hunger/desklife_landpair.go, internal/portfolio/hunger/desklife_landing.go, scripts/land_queue.sh, scripts/cognition/statecard.sh]
mech: [mech#名册盲]
immune_layer: [机制防呆]
summary: 票桌 closed=lateral latest-of{close,reopen} act='close'——无 act 票 lateral 空集→NULL 非 false，裸 NOT closed 消费面结构性返 0 行（#97418 实证 16 张 NULL 票隐形）；销/复开/升格判词撞名词叙事（销案先例/已销工单/复开条件）误销四案在案；O 代票 desk.id≠O 号 ticket_no 臂缺失回执失明；落定事实面全量装载把列车入列/落地败当落定证成。修法=视图 COALESCE(false)+判词界符守卫+ticket_no 双键臂+note 引证头锚 ^.{0,80}+落定事实面 ^(落成|落地 |结案) 白名单。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
scenes: [票桌生命周期, 自动销案, 落定事实, 视图 NULL 语义, 判词正则, 双键匹配]
evidence_refs:
  - type: ticket
    ref: O-99590
  - type: doc
    ref: migrations/fin_0387_ticketdesk_open_null.sql
  - type: doc
    ref: internal/portfolio/hunger/desklife.go
---

## 事实/症状

O-99590 工单立案实证（#97418 自我席）：

1. **closed NULL 失明**：`ops_ticket_desk.closed` = lateral 取
   latest-of{close,reopen} act 判定——票无任何 act 时 lateral 子查询
   空集 → `closed`=NULL 而非 false。消费面若写裸 `NOT closed`（三值
   逻辑 NULL→不命中）结构性返 0 行；`closed IS NOT TRUE` 同票返
   20 行。生产实证 16 张 NULL 票隐形。statecard.sh OPEN_T 段即此形。
2. **销判叙事误中**：`ops_act_parse` close/reopen/promote 判词正则
   无界符守卫——「销案先例」「已销工单」「复开条件」「升格上桌先例」
   名词叙事全部命中 act=close/ reopen/promote。实证四起误销案：
   #12643/#15636/#17112/#19499（引证/复盘文把他票号带进判词语境）。
3. **ticket_no 失明**：O 代票 `ops_ticket_desk.id`≠O 号（desk id
   79307 ↔ O-70440）——回执/支名只载 `O-<no>` 的票永不命中
   `O-<desk.id>`/`工单#<desk.id>` 谓词；#79307 落成+部署毕仍挂开。
4. **落定事实面误收**：`deskLandingSweep`/`deskLandShas` 对
   seat=落地件/event=落地 全量装载——「列车入列」（入队快照）、
   「落地败」（合并失败）行尖=被当落定证成；另 note 尾散文引证
   「参照 O-N 先例」充当交付实据。

## 根因

- lateral 空集→NULL 是 SQL 三值逻辑经典坑：视图层把「无判定」
  物化成 NULL，下游每个消费点都要记得 IS NOT TRUE——漏一处即失明。
- 判词正则裸词匹配不带右界符：中文叙事里「销案」既作动词判词又作
  名词话题，词形无法区分，必须靠后随界符（破折号/冒号/逗号/句号/
  分号/括号/行尾）切分「判词用法 vs 叙事引用」。
- 票号双空间：desk.id（行 id 域，工单#<id> 锚）与 O 号（ticket_no
  列，O-<no> 锚）是两套命名空间——O 代票两值不同，单键谓词必失明
  一侧；且 `工单#<ticket_no>` 不能配——工单# 词位语义=行 id 域，
  两空间串味会误锚。
- 落定事实面与事件分类未同源：fin_ticket_lifecycle ev 分类早已分
  train/reject/landed 三态，desklife 侧却全量装载落地件行——两径
  判据漂移，「入队≠落地」在代码层被抹平。

## 修法（fin_0387 + desklife/land_queue/statecard 五面同 commit）

1. **视图归一**：`ops_ticket_desk` 重建，`closed` 列包
   `COALESCE(lateral 判定, false)`——无 act 票 closed=false 非 NULL，
   `NOT closed`/`IS NOT TRUE`/`IS FALSE` 三形态语义归一；存量 16 张
   NULL 票随视图重建即时现形，列序列名不动（OR REPLACE 兼容律）。
2. **判词界符守卫**：`ops_act_parse` close/reopen/promote 三族判词
   尾部加 `([——：:，,、。；;（(]|$)` 界符要求——真判词行（销——/
   销:/销案——/裁定落+销/已销+界符）全保留，名词叙事结构性出局。
   接续判词不动：「工单#N接续」系跨票引证钦定锚定形（#19507 教训
   行原文），接续 act 不闭票无误销面。
3. **ticket_no 双键臂**：`deskDeliveredSweep`/`ticketLandState`/
   `ticketDeliverable`/`deskLandingSweep`/land_queue CLOSESET 五处
   票号谓词同源加 ticket_no 臂——`O-<ticket_no>` 前缀形配 note 头锚
   与 ticket 列整值 `^O-<no>$`；`工单#<ticket_no>` 不配（词位=id 域）。
   land_queue JOIN 改 `d.id=n.tid OR d.ticket_no::bigint=n.tid`，
   SELECT 取 `d.id`——销行 `工单#<desk.id>` 锚正确行。
4. **引证头锚**：note 内票号引证收窄 `^.{0,80}` 头位——回执行尾
   「参照 O-N 先例」散文引证不再充当交付实据；`ticketNums` note
   提取改首个命中单条（多引叙事票不再把深位引证号收进支名候选）。
5. **落定事实面白名单**：lands 查询 `note ~ '^(落成|落地 |结案)'`，
   rejects 查询补 `event='落地拒' OR note ~ '^落地败'`——列车入列/
   落地暂缓非落定事实；`deskLandShas`/字面配对同判据收窄（两径
   同源律）。
6. **消费面兜底**：statecard.sh `NOT closed`→`closed IS NOT TRUE`
   （视图修复前的陈旧库/旁路消费防御纵深）。

## 验证锚

- `desklife_opennull_test.go` 8 案：ticket_no 臂非码销/异号负例/
  引证头锚/落定面非事实（列车入列·落地败·落地暂缓）/旧败行返修在飞/
  o 前缀支名+ticket_no 联合案/ops_act_parse 叙事守卫案。
- `land_queue_test.sh` O-99590 段 5 断言：o 前缀支名→ticket_no 命中
  销行写 d.id / O-N commit 面同 / closed=NULL 票照销 / tno 异号零销
  / 销行不写 O 号域——全绿 164/164。
- statecard/run_inflight/run_econ 三桩测同步谓词形全绿。
- 视图/act_parse 与前版 diff 逐行核=只动目标谓词（fin_0385/fin_0354
  基线比对）。

## 教训

- **lateral 空集三值语义**：latest-of 聚合 lateral 在无匹配行时产
  NULL——视图层凡派生布尔列必须 COALESCE 钉死默认值，否则每个
  `NOT col` 消费点都是潜在失明面；审计视图布尔列先问「无数据时
  是 true 还是 NULL」。
- **判词正则必带界符**：中文工单语料里动词判词与名词话题同形
  （销案/复开/升格），裸词匹配=叙事误伤；界符集=破折号/冒号/逗号/
  句号/分号/括号/行尾，漏一个界符形就是一个误中面。
- **票号双空间显式建模**：行 id 域与业务号域并存时，谓词必须显式
  声明每臂服务哪个空间（工单#=id 域、O-=ticket_no 域），混用=串味。
- **TSV 桩 IFS 坑**：bash `IFS=$'\t' read` 对 tab（IFS 空白字符）
  连续分隔符坍缩为空单分隔——空字段无法用 `\t\t` 建模，NULL 态须用
  字面量标记（本例 `NULL`）并在桩侧按「非 t=未销」语义评估。
- **落定事实面与事件分类同源律**：凡「X 是事实」的装载面，判据须与
  分类器（lifecycle ev 三态）逐字同源——全量装载+事后字面配对=
  入队/败局被当落定的结构性假证成。
