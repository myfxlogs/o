---
id: information-schema-permission-blind-spot
title: information_schema 只显有权表——permission denied ≠ 表不存在
kind: pit
date: 2026-12-03
source: O-54610 组合风险帽 recon（fin_trx_account/fin_cmc_positions 误判缺席）
---

# 权限盲区致「表不存在」误判（O-54610 实证）

**坑形**：用受限角色（roster_rw/RO 用户）查
`information_schema.tables` 做「表存不存在」探针——结果集只含
该角色有任一权限的表。`fin_trx_account`/`fin_cmc_positions`/
`fin_cmc_account_summary` 在生产 fin 库**实存**（fin_0046 迁移
已应用、o-core 'o' 用户正常读写），但 roster_rw 查
tables/columns 全空、直接 SELECT 报 `permission denied`——
极易误读为「表不存在/数据面缺口」，进而把设计建立在错误前提上
（本票初判「cmc/trx 数据不在 c.pool 可达面」险些走偏）。

**判别**：`permission denied for table X` 与 `relation does not
exist` 是两种错——前者=表在无权，后者=真缺席。探表存在性应用
`to_regclass('public.fin_trx_account')`（不依赖表级权限返回
NULL/名）或迁移册/写者代码对拍，别用 information_schema 当
全景探针。

**同族盲区**：`\d`、`pg_catalog` 直查同受权限过滤；多 schema
库（fin DB 内含 meta schema 杂项表）更须注意 schema 归属。
