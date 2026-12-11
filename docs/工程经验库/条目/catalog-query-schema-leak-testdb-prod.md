---
schema_version: 2
id: catalog-query-schema-leak-testdb-prod
kind: pitfall
risk: high
status: verified
keywords: [catalog 查询 schema 限定, pg_trigger pg_proc pg_class, t_* 测试 schema, O_TEST_PG_DSN 误指生产, bridge-audit 假阳, testdb 隔离]
scope: [scripts/check_*.sh, scripts/audit/, internal/platform/testutil, internal/platform/pgguard, migrations/]
summary: PG catalog 视图（pg_trigger/pg_proc/pg_class/role_table_grants/timescaledb_information）全 schema 可见——审计查询不带 namespace 限定则 t_* 测试 schema 同名对象混入计数假阳/假阴；测试 DSN 误指生产则 t_* schema 直接落 prod o 库。双闸=写侧 CheckTestDSN fail-closed（端口 5434-5438+o_test 族库名）+读侧 catalog 查询一律 schema 限定+prod 零测试形残留对拍闸
first_seen: 2026-12-11
last_verified: 2026-12-11
evidence_refs:
  - type: ticket
    ref: O-100014（落地链完整性三缺陷批修——round_fresh reviewing 轮次界+测试隔离+schema 限定同型普查）
  - type: prod_fact
    ref: prod o 库 t_core_22464839 测试 schema×231 表实证（bridge-audit 假阳堵链）；prod 集群 o_test 空壳库实证（已 DROP）
related: [timescaledb-info-views-cross-schema-guard, migration-number-collision]
---

# catalog 查询跨 schema 泄漏 + 测试面误指生产（O-100014）

两面同族——**名空间边界没钉死**：

## 读侧：catalog 查询必须 schema 限定

`pg_trigger`/`pg_proc`/`pg_class`/`information_schema.*` 是集群级
catalog——**全 schema 可见**。审计脚本按表名/触发器名/函数名
裸查不 limie namespace 时，测试 schema（`t_<pkg>_<rand>`）里的
同名对象混入计数：

- `check_bridge_registry.sh` 触发器对拍：`c.relname=X AND
  t.tgname=Y` 无 `relnamespace` 限定 → t_* 同名触发器混入=假阳
- `check_schema_live.sh`/`check_ops_chain.sh`/`ops-event-act-
  projection-purity.sh` 同型（tgname/proname/regclass 裸查）
- `role_table_grants` 五处只滤 `table_name` 不滤 `table_schema`
- `md_1122` timescaledb_information.jobs 守卫——同型已在
  O-100006 条目立（`hypertable_schema=current_schema()`，注意
  不能写死 'public'——测试 schema 迁移时超表落 t_* 名下）

**判据**：凡 catalog/信息_schema 查询面向「public 业务对象」，
必带 `relnamespace='public'::regnamespace` /
`table_schema='public'` / `pronamespace='public'::regnamespace`
或 `current_schema()`（迁移内语义=落点 schema）限定。

## 写侧：测试 DSN 必须 fail-closed 指测试实例

`O_TEST_PG_DSN` 误指生产（SSH 隧道使 prod 看起来像 localhost）
时 testutil 直接在 prod o 库 `CREATE SCHEMA t_*`——schema GC
只清测试实例，prod 上的 t_* 是永久污染。修法=`pgguard.
CheckTestDSN`：端口白名单 5434-5438（o-postgres-test 族）+
库名 `^o_test(_s[0-9]+)?$|postgres`，违例 t.Fatal/返回 error
（fail-closed 不静默 skip）。**所有自建池径都要过闸**——
testutil.Pool/PoolIsolated/ShareMain setup/pgguard_test/
onboard deny 池五入口在案；新增直连 O_TEST_PG_DSN 的测试件
必须同接。

对拍兜底=`scripts/check_testdb_isolation.sh`（check_all 链）：
prod fin/md 双侧 `pg_namespace ~ '^t_'` + `pg_database ~
'^o_test'` 零容忍——写侧闸被绕过时读侧仍能兜住。
