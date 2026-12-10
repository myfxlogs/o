---
schema_version: 2
id: audit-red-anchor-no-standing-coverage
title: AUDIT_RED 显跑锚≠常驻回归——修复唯一锚挂 env 闸=check_all 全 skip 零报警
kind: pitfall
risk: medium
status: verified
keywords: [AUDIT_RED, audit锚, 显跑, 常驻回归, check_all, 豁免前提时效, depExemptPremiseDead]
scope: [internal/portfolio/hunger/audit_*_test.go, AUDIT_RED 门控测试族, 注册式豁免面]
source: 工单O-99950 残口复核——depExemptPremiseDead 前提判定唯一回归锚 TestAuditGateOpenExemptionStale 挂 AUDIT_RED=1 env 闸，check_all/常规 go test 全 skip；机制生产实证已愈（O-99620 deploy 后豁免行止+失明行起报）但失守零常驻报警
---

# AUDIT_RED 锚只在修复期手动复证——常驻回归须 env-free 孪生件

## 病灶（O-99950 复核实证）

`audit_1209_gateexempt_test.go` 的 `TestAuditGateOpenExemptionStale`
首行 `os.Getenv("AUDIT_RED") != "1" → t.Skip`——设计语义=审计
RED 期显跑锚（修复完成后留档不扰常测）。副作用：被修机制
（`depExemptPremiseDead` 豁免前提逐拍实判）**唯一**回归锚在
check_all/go test 常规面全 skip——此后任何人改坏前提判定
（删 case/反转返回/键名漂移），全链照绿零报警。审计锚的
「修复期显跑」定位与「终身回归」定位是两件事，混用=覆盖假象。

## 判式

凡 AUDIT_RED/env-gated 锚修复的机制，收口前自问：**常规测试面
（go test 无 env / check_all）下失守可见吗？** 不可见则补
env-free 孪生锚——同形桩景（真册条+生产同形键值）逐态断言，
禁借 depFixture 类「换空被测面」夹具（那正是被测对象本身）。

## 落点（O-99950）

- `depblind_exemptpremise_test.go`：闸开=true→失明升件在+豁免行
  缺席；闸关=false/键缺席（GetBool 读败=exec 面 fail-closed 同式）
  →豁免行在+失明升件缺席——三态常驻双向锚。
- 生产对拍链（销案证据）：O-99620 deploy 23:17→xvenue_open_gate
  豁免行止于 deploy 前最后一拍（#97253-56 @12-09 00:28，24h 去重
  节律内）→失明行 #100364-71 即刻起报（前提灭失路径生产实走）→
  O-99740 deploy 01:25 修消费活性判据后 xvenue 对全静默（消费真活
  =既不豁免也不失明，健康零行）。

## 分层

- `go-test-dsn-env-skip`：env 门控的**运行前提**（DSN）缺席=skip
  已 loud-FAIL 化——本条管 env 门控的**锚本身**（测试被跳过）。
- 两者同族：env 既能开门也能关门，skip 径必须 loud。
