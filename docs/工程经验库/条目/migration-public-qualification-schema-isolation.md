---
schema_version: 2
id: migration-public-qualification-schema-isolation
kind: pitfall
risk: high
status: verified
keywords: [迁移, public schema, search_path, 测试schema隔离, CREATE FUNCTION, 触发器, pgstore.Migrate, 工单53449]
scope: [migrations/*.sql 全谱, testutil 共享 schema 测试基架, plpgsql 函数/触发器 DDL]
summary: 迁移 SQL 内写显式 public. 限定（CREATE FUNCTION public.x）=测试 schema 下对象建到 public 而非测试 schema——测试 schema 里旧版函数/触发器残留（fin_0191 裸名先例建在测试 schema），迁移「施用了却静默无效」；生产 public 下恰好正确=纯测试期假红难定位。正形=迁移内对象名一律裸名随 search_path（fin_0191/0193 全谱先例），禁显式 public. 前缀。
first_seen: 2026-12-03
last_verified: 2026-12-03
skills: []
evidence_refs:
  - type: task
    ref: 工单#53449（ops-event-act-direct-write-seal）
  - type: doc
    ref: migrations/fin_0315_ops_event_act_write_seal.sql
---

## 事实/症状

工单#53449 迁移 fin_0315 写：

```sql
CREATE OR REPLACE FUNCTION public.ops_event_act_trg() ...
```

测试 schema（t_hunger_xxx 形）施用迁移后：直写禁闸触发器在案
（BEFORE INSERT 触发器 CREATE 语句裸名=随 search_path 建在测试
schema），但投影函数体仍是旧版无 set_config——正路 ops_event
写件被自己的闸拒（「直写禁」SQLSTATE P0001）。生产 public schema
下一切正确——**同一份迁移生产对/测试错**，调试第一印象是闸逻辑
错而非 schema 错位。

## 根因

testutil 共享 schema 基架：测试在独立 schema（search_path 指向它）
跑 pgstore.Migrate 全链——迁移内裸名对象随 search_path 落测试
schema，是隔离机制的承重墙。显式 `public.` 前缀把对象钉死到
public schema：测试 schema 里同名旧版对象（上游 fin_0191 裸名
所建）不被覆盖，闸与函数**跨 schema 两半**——一半新一半旧。

## 正形/纪律

- 迁移内 CREATE/ALTER/DROP 对象名一律**裸名**——fin_0191/0193
  全谱先例如此；schema 归属由施用上下文 search_path 决。
- 复核信号：迁移 diff 见 `public.` 前缀=红旗必追问（唯一合法
  例外=跨 schema 引用型查询非 DDL 对象创建）。
- 调试信号：触发器在案而函数行为旧=先核对象 schema 归属
  （`SELECT nspname FROM pg_proc p JOIN pg_namespace n ON
  n.oid=p.pronamespace WHERE proname='x'`）非疑逻辑。

## 证据

- check: TestActWriteSeal 案②正路写件（ops_event 投影径）
- result: public. 限定版 n=拒写误伤（直写禁误触）→裸名版全绿
- ref: 工单#53449 commit（同 commit 条目入库）

## 反证条件

- check: testutil 基架改 public 单 schema 共享
- falsifies_when: 测试不再用独立 schema（基架文档明示废弃隔离）

## 适用边界

所有会被 testutil/pgstore.Migrate 施用的迁移 SQL。生产直压
public 的运维手件不受影响（本即 public）。

## 伴生量表

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a

豁免由：迁移 schema 归属是静态结构坑，TestActWriteSeal 类迁移
施用测即永久闸——量表无运行期可挂面。
