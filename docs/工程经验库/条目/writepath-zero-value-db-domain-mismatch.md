---
schema_version: 2
id: writepath-zero-value-db-domain-mismatch
kind: pitfall
risk: high
status: verified
keywords: [写径归一, NOT NULL违例, CHECK闭集, numStrZero, netRoleStr, LiabilityQty, Go零值, PG测试静默skip, O_TEST_PG_DSN, DB_DSN, fin_perf_nav_input, O-100003]
scope: [internal/ledger/* 写径, PG schema CHECK/NOT NULL 域, Go struct 零值→DB 列域归一, 本地 PG 测试环境变量]
mech: [契约漂移]
immune_layer: [测试]
summary: 域包写径把 Go 零值（nil *big.Rat/空串枚举）直通 DB NOT NULL/CHECK 列——编译过单测绿但 PG 落账必炸；且本地 PG 测试误用 DB_DSN（正确变量=O_TEST_PG_DSN）全静默 skip，真库径从未跑过，bug 潜伏到接线首测才现形
first_seen: 2026-12-11
last_verified: 2026-12-11
skills: []
scenes: []
---

## 病灶

`fin_perf_nav_input` 两列域与 Go 侧零值不配：

1. `asset_qty`/`liability_qty` = `numeric NOT NULL DEFAULT 0`——
   collector 腿 `LiabilityQty` 恒 nil（无负债腿），`numStr(nil)`→
   NULL→23502 违例；
2. `net_role` = `CHECK IN ('aggregate','component','standalone')`——
   腿 `NetRole` 零值 `""` 直通→23514 违例。

两类同构：**DB 列有闭域/非空约束，Go struct 零值不在域内**——
写径必须归一（numStrZero nil→0、netRoleStr ""→standalone，
同 capitalClassStr 既有律）。单测全绿假象=夹具腿恰好全字段
赋值；接线 collector 产真零值腿才引爆。

放大器：本地跑 PG 测试误用 `DB_DSN`——testutil 只认
`O_TEST_PG_DSN`，未设即 `t.Skip` 全静默，「N 测绿」里 PG 径
可能零执行。真库径首跑（O_TEST_PG_DSN+o_test 库）立现两违例。

## 处置

- 写径归一件：`numStrZero`（NOT NULL 数量列 nil→0）+
  `netRoleStr`（空枚举→standalone）落 store.go，与
  capitalClassStr 同律——**凡 DB CHECK/NOT NULL 列对应 Go
  可空字段，写径必须显式归一，禁靠 DEFAULT 兜底**（DEFAULT
  只在列缺席时生效，显式 NULL 仍违例）。
- 测试环境钉死：PG 测试一律 `O_TEST_PG_DSN`（本机
  `postgres://o:o@127.0.0.1:15433/o_test`——o_test 库需先
  CREATE）；跑「全绿」报告前确认 Skip 计数=0。

回归锚：`TestPerfnavStrikeShadowWrite`（cmd/core）——stub 全
零值腿（无 LiabilityQty/无 NetRole）→WriteStrike→GetStrike
全链 PG 实证；perfnav 包 76 测 O_TEST_PG_DSN 真库径全绿。

## 证据

- check: `SELECT conname FROM pg_constraint WHERE conrelid='fin_perf_nav_input'::regclass`
- result: net_role CHECK + asset/liability_qty NOT NULL 在案；
  修复前 WriteStrike 首腿即 23502/23514
- ref: O-100003 B1 接线首测 perfnav_strike_test.go:74 FAIL 实录

## 反证条件

- check: 域包写径全面审计——若发现既有列已用 COALESCE/DEFAULT
  兜底或字段全 NOT NULL 对应 Go 非指针类型，则「零值直通必炸」
  论断限于「Go 指针/空串枚举 ↔ DB NOT NULL/CHECK」配对。
- falsifies_when: 发现 numStr 族调用点已对全部 NOT NULL 列
  做 nil→0 归一（则本条目仅余测试环境变量教训）。

## 适用边界

仅约束「Go 零值 → DB 列域」写径归一：指针 nil/空串枚举对
NOT NULL DEFAULT/CHECK 列必须显式归一。读径相反——NULL 列
读回必须可 nil（numRat 已守）。测试面教训通用：环境变量名
错=静默 skip，「绿」不等于「跑了」。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：写径违例无运行时 gauges 谱系——检测面
  =go test -v Skip 计数审计+check_all 全谱，本地 O_TEST_PG_DSN
  缺席即整族 PG 径静默 skip 是流程坑非运行坑）
