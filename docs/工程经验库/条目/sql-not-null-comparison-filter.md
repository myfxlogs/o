---
schema_version: 2
id: sql-not-null-comparison-filter
kind: pitfall
risk: medium
status: verified
keywords: [SQL, NULL三值逻辑, NOT EXISTS, WHERE过滤, max聚合空集, 谓词静默全滤, PostgreSQL, 工单57799]
scope: [PostgreSQL 谓词设计, 剔件/豁免子查询, NOT 包裹比较式, 聚合 max 空集语义]
summary: WHERE 中 NOT (标量比较) 形，比较任一操作数为 NULL（典型=max() 空集返 NULL）时整个比较=NULL、NOT NULL=NULL，WHERE 视 NULL 为不满足——结果集静默全滤空。实证 hun­ger deskorphan 探针剔件初版：无回执票全部被滤池=探针永久失明。正形=NOT EXISTS 关联子查询（NULL 免疫——行不存在即假，无三值逻辑陷阱）。
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: []
evidence_refs:
  - type: task
    ref: 工单#57799（deskorphan-lifecycle-aware）
  - type: doc
    ref: internal/portfolio/hunger/deskorphan.go（NOT EXISTS 正形在案）
---

## 事实/症状

工单#57799 探针剔件初版用「比较+NOT 包裹」形：

```sql
AND NOT (
  (SELECT max(r.ts) FROM ops_event r WHERE <回执匹配>)
  > COALESCE((SELECT max(j.ts) ... 打回 ...), '-infinity')
)
```

跑测全池计零——无回执无打回的正常票也全被滤。病理链：

1. 无回执行时 `max(r.ts)`=NULL（聚合空集语义）；
2. `NULL > anything`=NULL（三值逻辑）；
3. `NOT NULL`=NULL；
4. `WHERE ... AND NULL`——NULL 视同不满足，行被滤。

净效果：**恰恰是无回执的票（多数派）全被剔件误杀**，与意图
完全相反；且假阴性无报错无日志——SQL 语义合法只是静默错。

## 根因

SQL 三值逻辑盲区：`NOT` 不翻转 NULL。直觉「NOT (cond)」=
「cond 不成立」只在二值世界成立；比较式涉 NULL 时「不成立」
（false）与「未知」（NULL）分岔，WHERE 对两者同待（都不放
行），业务语义通常只想挡 false 不欲挡 NULL。

## 正形/纪律

- **剔件/豁免一律 NOT EXISTS 关联行存形**：

```sql
AND NOT EXISTS (SELECT 1 FROM ops_event r WHERE <回执匹配>
  AND r.ts > COALESCE((SELECT max(j.ts) ...), '-infinity'))
```

行不存在即假、存在即真——二值无 NULL 位，COALESCE 只负责
内层时间界语义不进外层真值。
- 凡写 `NOT (`包裹比较式先自问：操作数可不可能 NULL？
  可能即改 NOT EXISTS 或显式 `IS NOT NULL` 防线。
- 复核信号：谓词涉及「空集常见」的子查询（max/count 外标量
  化）+外层 NOT=高危形，code review 见此形必追问 NULL 径。
