---
id: condreq-gap-without-board-row-orphan
title: fin_condition_gap 请托不上榜——升件销后孤儿无入口
kind: pit
date: 2026-11-29
source: 工单O-46775（升件#46278 引证销后 gap#1519 仍 pending 成孤儿——Act 条件请求榜 30d 零行实证）
---

# 请求盒与榜单双写面断裂（O-46775 实证）

**坑形**：`fin_condition_gap` 是条件请托正本（pending 撞=刷新非重行，
复役硬闸读 state），但 Act 条件请求榜只读 `ops_event event='条件请求'`
行——两写面从不联动。gate 臂（dcd/volsell 复役、holding 分流）与
condreq.Request 各调用点只写 gap 不写榜行 → 请托对 Act 页**物理隐身**。
处置「升件#N→引证」后升件离榜，gap 仍 pending：用户以为已处理，
臂永停；condreq.Resolve 零调用，结案只剩手工 UPDATE。

**判别**：fin_condition_gap pending 行数 > 0 但 ops_event
`event='条件请求'` 近窗零行——两表对账即现孤儿面。推广：凡「正本表
+展示榜」双层结构，写正本处必须同事务落榜行，否则展示层恒盲。

**修法**：condreq.Request/RequestTx 单点收口——新 pending 行
（xmax=0 判插入非刷新）同事务 INSERT ops_event 条件请求行，
note 头引 `fin_condition_gap#<id>`；榜 open 谓词对链行改查
gap.state（请托真态=盒 state，引证行不单独销链行防「引了≠结了」
复发），无链旧行沿用引证谓词。sem_matrix 需先给写者 seat 入册
（条件请求×condreq，fin_0280）。

**验收**：连败自停后 Act 榜见行；gap 结案（feishu 钮/手工 UPDATE）
榜行自闭；pending 刷新不重榜（防刷屏）。
