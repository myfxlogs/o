---
schema_version: 2
id: go-byte-trunc-splits-utf8-pg-22021
kind: pitfall
status: verified
risk: high
source: 工单O-99870——desklife desk_stale 升件写败 #79168 实证：note 字节截 n[:60] 劈开 UTF-8 多字节符→PG invalid byte sequence 22021，升件静默丢（24h 窗去重下次拍才见）
keywords: [UTF-8, 字节截断, rune截断, SQLSTATE 22021, invalid byte sequence, Go string切片, PG写败, 升件静默丢, desklife, livedrought]
---

## 事实/症状

ops_event #79168（2026-12-07）：`hungertick desklife_probe 败:
票桌陈腐升件写败 id=27003: ERROR: invalid byte sequence for
encoding "UTF8": 0xe5 0xe2 0x80 (SQLSTATE 22021)`——desk_stale
升件 INSERT 被 PG 拒，整票陈腐告警丢失。

## 根因或策略解释

Go `s[:N]` 按**字节**切；PG text 列按 **UTF-8 字符**校验。中文
等多字节符（3B/字）跨字节界被劈开→孤立 lead/continuation byte
→非法 UTF-8→22021。数据源本身合法（`left(note,80)` 是 PG 字符
截断产合法串），病灶在 Go 侧截断。三处同型：
`desklife_premise.go` n[:60]（票 note→升件，实证中弹）、
`livedrought.go` msg[:80]（err.Error()→live_drought 判词→升件，
同 PG-bound 潜伏）、`desklife_dangleclose.go` seg[:150]（内存
判读未入库，同类顺手根修）。

## 处置

一律 `if rs := []rune(s); len(rs) > N { s = string(rs[:N]) }`
——仓内先例 replay.go:248/miner_draft.go:80 同式。回归锚=
TestDesklifeDecayUTF8Boundary：构造字节 60 正劈第 15 个「测」
首字节的票 note，旧径复现 22021、新径升件落账 utf8.ValidString
双证。

## 证据

- check: `O_TEST_PG_DSN=… go test ./internal/portfolio/hunger/ -run TestDesklifeDecayUTF8Boundary`
- result: 旧码 FAIL（ERROR 22021 0xe6 0xe2 0x80 逐字复现 #79168）；新码 PASS+全包 279 绿
- ref: 工单O-99870；ops_event #79168

## 反证条件

- check: 任一 `[:N]` 字节截作用于可能含非 ASCII 的串且结果入 PG/文件
- falsifies_when: 全仓 grep `[:[0-9]]` 逐面审计零 UTF-8 可达径

## 适用边界

凡 Go 侧对 DB/外部来源文本做定长截断：**先问目标编码**——入
PG text/jsonb、写文件、过 HTTP 头=必须 rune 截；纯 ASCII 域
（sha[:12]/slug）不受影响。审计法=grep `\[:[0-9]+\]` 逐处判
数据源字符集。

## 伴生量表

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: 豁免——编码判据非运行量表
