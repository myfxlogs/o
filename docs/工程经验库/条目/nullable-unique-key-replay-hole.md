---
id: nullable-unique-key-replay-hole
title: 幂等键列禁 NULL——UNIQUE(NULL) 不冲突=重放双发后门（PG 实证）
kind: pit
date: 2026-12-10
source: O-99995 perfnav fin_perf_nav_flow.dedupe_key（CTO 裁定 08:40——COS 实证）
---

# 把可空列当幂等键（perfnav 资金流 dedupe_key 实证）

**坑形**：`dedupe_key text`（可空）+ `UNIQUE(dedupe_key)` +
`ON CONFLICT DO NOTHING`——PG 语义里 NULL≠NULL，UNIQUE 对
NULL 行**永不冲突**。同一 subscription/redemption 事件重放
时要么传 NULL（多行并存=重复发份额污染份额台账），要么
依赖调用方自觉——幂等承诺在 schema 层是空话。

**修法（双层 fail-closed）**：
1. **schema**：`NOT NULL` + `CHECK (btrim(col) <> '')`——
   空串虽非 NULL 但同样是无效键（多空串行互撞被 DO NOTHING
   静默吞=另一种丢账）；owner 特殊路同不得留 NULL 后门。
2. **writepath**：写函数对空/空白键显式拒（error 非静默
   跳过）——DB 约束是兜底，应用层先给可读错误。

**判读**：凡 `UNIQUE + ON CONFLICT` 幂等设计，先问三件——
键列可空吗？空串算不算键？冲突时是 DO NOTHING 静默吞还
是显式报？幂等键的"唯一"必须在**所有合法行**上成立，
NULL/空串任一可钻=后门。
