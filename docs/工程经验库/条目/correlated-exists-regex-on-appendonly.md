---
schema_version: 2
id: correlated-exists-regex-on-appendonly
kind: pitfall
risk: high
status: verified
keywords: [ops_esc_pending, 相关EXISTS, 正则, append-only, 物化, MATERIALIZED, CTE内联, 视图超时, O-49000, fin_0285]
scope: [migrations, ops_event读面, 视图性能]
summary: 视图内相关 EXISTS×正则扫 append-only 大表=O(候选×全表)
  结构性超时；修法=引用抽取一次物化集反连接，且 CTE 必须
  AS MATERIALIZED 钉死（否则内联回子查询逐行重扫只提速 2×）。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49000
  - type: doc
    ref: migrations/fin_0285_esc_pending_fastpath.sql
  - type: server_fact
    source: postgres
    query: "EXPLAIN ANALYZE 新旧 ops_esc_pending 视图读径计时"
    observed_at: 2026-11-30T07:45:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

`ops_esc_pending`（fin_0230 簇折叠版）单读 ~40s——三层相关 EXISTS
（升件#id 直引 / 升件#N-M 区间引 / 簇签处置销）每候选升件行对
`ops_event`（47k 行 append-only）做 `note ~ 正则` 全扫，734 候选×3
谓词≈百亿级行正则求值。dispatch/唤知读径 30s 超时常发（工单#49000：
轮285三连、306/308 三拍实证，本拍双杀伴读败升件）。

## 根因

两层：

1. **算法复杂度**：引用判定写成"每行 EXISTS 全表正则"，而引用集
   （升件#id/区间/簇签）本质是**可一次抽取的小集**——正则求值被
   放大了候选行数倍。
2. **CTE 内联陷阱（更隐蔽）**：朴素改写用 CTE 物化引用集，但 PG12+
   对多引用 CTE 默认可内联——EXPLAIN ANAYLZE 实证引用集被拉平回
   相关子查询逐行重扫（loops=239/40，bitmap 每轮 5k+ 行），提速
   只剩 ~2× 仍超时。性能改写必须 `AS MATERIALIZED` 钉死并 EXPLAIN
   验证 loops=1。

## 修法与保真

- `regexp_matches(...,'g')` 全表扫一遍出 idrefs/rangerefs/sigrefs
  小集（百行级），反连接 NOT EXISTS 对物化集——成本 O(候选×全表)
  → O(全表×1)。实测 40s → 0.73s。
- **逐谓词对拍 fin_0230 原文**：直引比对是文本插值 `'升件#'||e.id`，
  `升件#007` 不引 id=7——抽取集若 `::bigint` 会误并（'007'→7），
  须文本比较 `ref_id = e.id::text`；区间引原文本就 `::bigint`，
  两侧口径不同不可混。抽取须 `'g'` 全量 + 逐行 `xts>e.ts` 时序过滤
  （旧引用行仍有销权，不能用"最新引用"近似）。
- 验收对拍：真库 734 候选三阶段（base/pend/latest）id 集合新旧
  逐层 diff=空 + 既有 `TestOpsEscPendingClusterFold` 机检全绿。

## 判例

bridge-predicate 判例族同型——谓词域/读径改写先对拍真库中间层
集合再谈性能；视图类性能修必须 EXPLAIN ANALYZE 看 loops，
"写了物化"≠"真的物化"。
