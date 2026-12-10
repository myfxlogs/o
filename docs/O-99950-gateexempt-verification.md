# O-99950 gate豁免前提时效残口复核——取证裁定书

票：O-99950（P2，O-99810 拆分件）· 席：Dev · 2026-12-10
对象：`depBlindWhitelist`/`depExemptPremiseDead` 豁免前提时效机制（O-99620 已 deployed 修复）

## 裁定：机制已愈；残口=唯一回归锚 env-gated 零常驻覆盖——已补常驻孪生锚

验收①「O-99620 部署后豁免前提是否仍可使用陈旧证据」=**否**，生产
三段链实证（ops_event 行号在案）：

| 时刻(UTC) | 事件 | 证据 |
|---|---|---|
| 12-09 00:28 | 最后 xvenue_open_gate 豁免行 | #97253-56（24h 去重节律内末批，deploy 前 ~23h） |
| 12-09 23:17 | O-99620 deploy=ok（merge c4963236） | #100384/#100385 |
| 12-09 23:11* | 前提灭失路径生产实走：四对失明行+升件即刻起报 | #100364-71（*落账先于 deploy ok 行=健康检查前容器已换新像，时序自洽） |
| 12-10 01:25 | O-99740 deploy=ok（修消费活性判据 md_eval_pulse） | #100913/#100914 |
| 12-10 全天 | xvenue 对**零行**——既不豁免也不失明 | 依赖对清单 #101231/#101623/#102124 在拍，xvenue scope 无任何失明/升件/豁免行 |

终态解读：gate=`exec.xvenue_open=true`（app_config 实读）下，
前提判定逐拍生效→豁免不再压账；消费面 O-99740 修复后真活→
失明不再误报——**健康零行=既不豁免也不失明的正确静默**。

## 代码面复核（残口全谱）

- `depBlindWhitelist`：全仓仅 4 条注册豁免，理由键全=`xvenue_open_gate`，
  `depExemptPremiseDead` switch 全覆盖——**无未派发理由键**。
- 前提读点：`config.Client.GetBool`→LISTEN/NOTIFY 快照逐拍重载
  （client.go Watch 径）——非常驻快照非注册时冻结。
- 读败口径：GetBool 败（键缺席/非布尔形）→`err!=nil→return false`→
  前提仍立豁免维持——与 exec 面（cmd/core/xvenue.go GetBool 败=未开
  fail-closed）同式，观测面未自创第三口径 ✓。
- 其余豁免支路均活值判：`consumer_family_retired`→deadStrategyTemplates
  逐拍实读 fin_strategy；`legSubReqOnly`/depLegSeen 宽限/签名去重——
  无静态快照前提。
- `faceBaselineWhitelist`：值=人工基线自由文本非机器理由键，无前提
  派发机制——面清单 diff 只压「新面」告警，陈旧条目仅随面消失休眠，
  不构成同类失明压制（异机制异层，不在本票扩面）。

## 残口与根修

**残口**：`depExemptPremiseDead` 唯一回归锚
`TestAuditGateOpenExemptionStale` 挂 `AUDIT_RED=1` env 闸——check_all/
常规 `go test` 全 skip（全仓 AUDIT_RED 引用仅 runbook 文档，无闸置位）。
机制失守=全链绿零报警。

**根修**（本支 `fix/o99950-gateexempt-premise`）：新增
`depblind_exemptpremise_test.go` 常驻孪生锚（env-free，真豁免册同形
桩景）：
- `TestDepExemptPremiseGateOpen`：闸开→失明升件=1 ∧ 豁免行=0；
- `TestDepExemptPremiseGateClosed`：闸关=false/键缺席（读败形）双子案
  →豁免行=1 携理由键 ∧ 失明升件=0。

实测 `go test -run TestDepExemptPremise` 4/4 绿（含 2 子案）。

## 边界确认

- 豁免面零扩大：depBlindWhitelist 册条未动，depExemptPremiseDead
  判定逻辑未动——只补测试锚。
- 未动资金方向/风险语义；零账行改动。
- canon `audit-red-anchor-no-standing-coverage` 同支沉淀（AUDIT_RED
  锚≠常驻回归判式）。
