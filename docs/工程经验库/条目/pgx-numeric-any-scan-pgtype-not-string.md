---
schema_version: 2
id: pgx-numeric-any-scan-pgtype-not-string
kind: pitfall
risk: medium
status: verified
keywords: [pgx, NUMERIC, pgtype.Numeric, Scan any, big.Rat, 精确读回, numeric(38,18), 浮点禁入, o_test]
scope: [internal/store, internal/ledger, pgx v5, NUMERIC 列读面]
immune_layer: [canon]
summary: pgx v5 把 NUMERIC 列扫进 any 落 pgtype.Numeric（Int×10^Exp 结构）非 string——按 string 消费直接 type-assert 败；读回权威面须走 pgtype.Numeric→big.Rat 精确有理转换或 SQL ::text 投影，float64 永不入径
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: doc
    ref: internal/ledger/perfnav/store.go:34
  - type: doc
    ref: internal/ledger/perfnav/decimal.go:9
---

## 事实/症状

O-99995 perfnav 落账后 `GetStrike` 读回 NUMERIC 列报
`perfnav: numeric 非 string 型 pgtype.Numeric`——写径
`numStr(*big.Rat)→decimal string→NUMERIC` 入库无恙，读径
`SELECT ... Scan(&any)` 期望 string 实得 `pgtype.Numeric`。

## 根因或策略解释

pgx v5 默认类型映射：NUMERIC→`pgtype.Numeric{Int *big.Int, Exp int32,
NaN, InfinityModifier, Valid}`，值=Int×10^Exp 精确有理。扫进 `any`
拿到的是该结构体非文本——`v.(string)` 断言必败（本案显式报错
非静默，属幸运形）。写文本须显式 `::text` 投影或
`pgtype.Numeric` codec。

## 处置

`numRat` 双形消费：`string`→ParseRat（::text 投影/外源串），
`pgtype.Numeric`→`big.Rat=Int×10^Exp` 精确有理（Exp≥0 乘 10^Exp，
<0 除 10^-Exp）；NaN/Infinity/nil-Int 显式拒。float64 永不入
权威径（验收⑦同律）。测试 DSN 正典=`.../o_test` 库（testdb_lease
注入形）——手指 `.../postgres` 库会让共享 schema 建面后
applyReset `DELETE FROM app_config` 报 relation-not-exist
假败（setup 快照走 public 兜底、reset 走 schema 定向的错位形，
现象迷惑性强）。

## 证据

- check: `O_TEST_PG_DSN=postgres://o:o@localhost:5434/o_test?sslmode=disable go test ./internal/ledger/perfnav/`
- result: 22/22 PASS（修复前 3 FAIL 全在 GetStrike numRat 断言）
- ref: internal/ledger/perfnav/store.go numRat/pgtype.Numeric 分支

## 反证条件

- check: pgx 版本升级后 `any` 扫描 NUMERIC 若改返 string/[]byte，
  string 分支仍兼容——双形并存不炸；若返 float64 则必须扩分支
  （违 float 禁令=不许扩，改投影）。

## 适用边界

pgx v5 NUMERIC/DECIMAL 列 `Scan(&any)` 面；`::text` 投影面不受影响
（返 string 走 ParseRat 分支）。money-path 全部 NUMERIC 权威读回
同此律。

## 伴生量表

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免：类型映射坑无运行期量表可挂——编译/测试期闸）
