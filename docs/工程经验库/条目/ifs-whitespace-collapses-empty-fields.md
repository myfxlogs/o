---
id: ifs-whitespace-collapses-empty-fields
title: read IFS=空白分隔符塌空场——可空字段位置记录必移位
kind: pit
date: 2026-12-11
source: O-100016③ 停滞老化探针首跑真账——ops_event#105055 字段错位实证
---

# IFS 空白分隔符塌空场（ticket_nudge_watch stall 臂首跑实证）

**坑形**：bash `while IFS=$'\t' read` 的分隔符是 IFS **空白类**字符
（tab/space 均属）——相邻分隔符被当作一个，**空字段被吞**。位置记录
（定长多列、列可空如 assignee=''）一旦某列为空，其后所有列左移一格，
下游 printf 按位取值全部错位——不报错、不炸，静默产错账。

**实证**：stall 臂 STALL_PENDING 用 tab 分隔六列，公池票 assignee 空
→ read 把 age 读进 asn、epoch 读进 age、thr 读进 ep、thr 落空——
ops_esc 落行 note 变 `assignee=6231 age=1796953808s thr=s`（epoch
当 age、秒数当 assignee），prefix epoch 位也错（`@3600`）——
24h 去重键失真=同停滞会重复升件。桩测全绿未捕：测试票 assignee
恒非空，空场从未走到。

**判别**：多列位置记录的分隔符若取自 IFS 空白集（tab/space/IFS
默认），空值列=静默移位。`IFS='|'`/`','` 等非空白分隔符不塌场
（read 只把非空白 IFS 当硬分隔）。

**修法**：位置记录一律用非空白分隔符（`|` 先例=全仓通用）；或
读前把空列占位符化（`COALESCE(col,'-')` 出参侧堵）。回归锚=至少
一条「中间列为空」的桩测案（本件案⑮=T-E1 assignee 空 dispatched）。

**推广**：SQL 出参→shell 位置消费的每一跳都要问「哪一列可空」。
「测试全绿而生产首跑即错位」=桩面覆盖盲区实证——可空列必须进
夹具，不能只测全字段非空的 happy path。
