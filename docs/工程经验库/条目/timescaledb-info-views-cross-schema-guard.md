---
id: timescaledb-info-views-cross-schema-guard
title: timescaledb_information 视图全 schema 可见——hypertable/jobs 在册闸必须限 hypertable_schema=current_schema()，create_hypertable 用 if_not_exists 正形无守卫直调
kind: pit
date: 2026-12-10
source: 工单O-100006（md_1121 两度 Land 驳回——首驳 to_regclass 门恒假致 compress 打非超表 22023；二驳 hypertables 成员籍查未限 schema，testdb 复现 t_a 同名超表在册令 t_b 守卫误判跳过建表必炸）
---

# timescaledb_information 跨 schema 守卫盲（O-100006 md_1121）

`timescaledb_information.hypertables`/`jobs` 是**库级视图——
含全部 schema 的超表与策略 job**，`hypertable_name` 不带
schema 限定。迁移幂等守卫若只按 `hypertable_name` 查在册，
他 schema（test/沙箱/并存 schema）同名超表在册即误判「本
schema 已建」，跳过 `create_hypertable` 后续 `ALTER … compress`
打到平表 → 22023；jobs 闸同型误跳=静默缺压缩/保留策略。

## 两代错误形态（同一病灶谱系）

1. `to_regclass('t') IS NULL` 门——表刚 `CREATE TABLE` 完必非
   NULL → create_hypertable 永跳过（首驳）。
2. `EXISTS(timescaledb_information.hypertables WHERE
   hypertable_name='t')`——跨 schema 同名超表在册即跳过（二驳，
   Land testdb 复现 t_a 超表在册 t_b 必炸）。

## 正形（md_1122/Land 钦定）

```sql
SELECT create_hypertable('t', 'ts', if_not_exists => TRUE);
```

关系名经 search_path 解析到**本 schema**——平表→就地转超表、
已超表→notice 跳过，天然幂等**无需守卫**。jobs 在册闸必须补
`AND hypertable_schema = current_schema()`（列名实测在
`timescaledb_information.jobs`，值形如 `public|md_funding`）。

## 判据沉淀

- **库级 catalog/信息视图做幂等守卫，谓词必须含 schema 限定**——
  `hypertable_name`/`table_name`/`view_name` 类裸名在多 schema
  库里不唯一；`current_schema()` 与建表解析路径一致。
- **「先查在不在再决定做不做」的守卫，本身就是竞态面**——
  能交给被调函数幂等参数（`if_not_exists`）的，别自建守卫。
- 迁移验证要**跨 schema 污染复现**：同名对象预置他 schema 再跑
  迁移，单 schema 顺跑测不出这类病（o_test t_a/t_b/t_c 三 schema
  实证：污染在册下正形直调+schema 闸双径全落）。
