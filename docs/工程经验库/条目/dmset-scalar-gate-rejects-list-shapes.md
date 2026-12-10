---
schema_version: 2
id: dmset-scalar-gate-rejects-list-shapes
kind: pitfall
status: verified
risk: high
source: 工单O-99840——O-99830 exec.open_freeze jsonb 数组方案上线即不可激活：CTO 按 spec 实测 dmconfig/DMSet 写拒「非标量形（[]interface{}——数字/布尔/字符串三形外拒）」
keywords: [dmconfig, DMSet, app_config, exec.open_freeze, 标量闸, jsonb数组, 逗号分隔字符串, 冻结闸, 激活径]
---

## 事实/症状

`exec.open_freeze` 以 jsonb 数组 `["dir_perp_mom"]` 形态设计并随
O-99830 落 master。CTO 按 spec 实测激活：dmconfig 写径 DMSet
**结构性拒绝**——「非标量形（[]interface{}——数字/布尔/字符串
三形外拒）」。代码读侧（GetStringList/ParseStringList）能读数组，
但**唯一 DM 写径写不进**=闸存在而不可激活，验收即死。

## 根因或策略解释

`internal/platform/config/dmwrite.go` DMSet 标量闸钦定：app_config
值=JSON 原生标量三形（数字/布尔/字符串），数组/对象/null/双编码
=结构性异类拒（audit_app_config_types 普查口径同源）。**域白名单
过 ≠ 写得进**——`exec.*` glob 覆盖让键进可写域，但值形还须过
标量闸。设计时只核了「键可写」（path.Match exec.*）未核「值形可写」
（DMSet 标量契约），=激活径断链。

## 处置

名单形改**逗号分隔字符串** `"dir_perp_mom,mt5_dir_mom"`（jsonb
字符串标量=DMSet 可写形）；读侧 `config.ParseStringList` 双形宽容
（数组=直插 SQL 宽容读/字符串=dmconfig 可写形），hedgeOpener 与
dcdexec 同源消费。备选案=每模板布尔键 `exec.open_freeze.<tmpl>`
（动态键不入 universe 字面量面）未取——单键逗号形审计面最简。

## 证据

- check: `go test -run 'TestOpenFreezeGate|TestDcdExecOpenFreeze' ./cmd/core ./internal/trading/dcdexec`
- result: 4 案绿（字符串多值逗号+空白命中/他模板放/键缺放/数组宽容读同拒）
- ref: 工单O-99840；CTO seatmail 2026-12-10 03:08 实证拒因原文

## 反证条件

- check: dmconfig 写 `exec.open_freeze='"a,b"'` 返回非零/报非标量
- falsifies_when: DMSet 标量闸放宽收数组形（契约变更则双形读仍兼容）

## 适用边界

凡「名单/集合」语义的 app_config 键：**值形设计先问 DMSet 标量闸**
——数组/对象天然出局，逗号分隔字符串或每项布尔键是仅有两形。
域白名单（dmwrite.go glob）与 config-write-domain.tsv 覆盖断言
只管「键域」，不管「值形」——两闸是串联非并联。

## 伴生量表

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: 豁免——配置面设计判据非运行量表
