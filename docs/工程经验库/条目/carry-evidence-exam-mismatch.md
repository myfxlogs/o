---
schema_version: 2
id: carry-evidence-exam-mismatch
kind: semantic_caliber
risk: high
status: verified
keywords: [收租族, funding-hedge, 证据分轨, 考题错配, confGate, min_hours, 毕业判据, EvidenceClass, carryLiveGate, 执行成本实证]
scope: [internal/portfolio/lifecycle/paper.go, internal/portfolio/lifecycle/carrytrack.go, internal/platform/execfam/evidenceclass.go, internal/portfolio/lifecycle/openprobe.go]
summary: 收租族收益=外在发布数据×数量（资金费率/基差收敛/权利金APR/停泊利率），非方向预测命题——拿方向族判据（48h墙钟+置信下界t检验）考核收租族=拿预测考题审结构命题，收租兵永毕不了业机器永不上岗；分轨后收租轨=执行成本实证（结算样本数/净捕获稳定性/费率界，且必须真仓真单）
first_seen: 2026-12-08
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: ticket
    ref: O-70590
  - type: ticket
    ref: O-99730
  - type: doc
    ref: internal/platform/execfam/evidenceclass.go
  - type: doc
    ref: internal/portfolio/lifecycle/carrytrack.go
---

## 事实/症状

funding-hedge 族 paper 策略攒够 funding 结算样本仍卡 paper→probe：
confGate 对 funding/swap/pnl fill 序列做 t 分布置信下界检验——
收租流按构造就是「多数小正+偶发大负」的肥尾序列，LB≤0 是常态
非病灶；即便侥幸过 LB，48h 墙钟判据对 8h 结算档的收租命题同样
错配（样本数≠墙钟——2.7 天 8 笔结算才是有效样本）。probe→live
段同理：收租族 probe 若无方向预测 fill，confGate 样本不足
fail-closed 永堵——收租族结构性永毕不了业。

## 根因或策略解释

判据面与命题面错配：方向族 alpha=预测命题，证据=方向准确性
（置信下界/墙钟观察窗合理）；收租族收益=发布数据×数量，证据=
执行成本实证（结算样本数/净捕获稳定性/费用界）。同一套「预测
考题」审两类命题=结构性错配——不是参数松紧问题是考题选错。
禁线：分轨只改考核面，钱径闸（live_switch/演习凭据/形态闸/
开仓侧闸）全继承不动；执行成本实证必须真仓真单（fin_cashflow
实账行），paper 虚拟 fill 不作数。

## 处置

- `execfam.EvidenceClass` 族属判据唯一真源（carry/predictive/""未定轨
  ——grid_spot 自有撮合证据面不归轨）；`fin_strategy.criteria
  .evidence_class` 开户快照（commitMint+xvenuepair 双径），散读
  回落模板册（册前 mint 旧行同判不双轨）。
- `promote()` 双段分轨：paper→probe 收租轨=结算样本数（≥8 笔
  funding/swap/pnl fill）+净额+回撤替墙钟+confGate；probe→live
  收租轨=`carryLiveGate` 真仓实证（funding_settle 实收≥4+正占比
  ≥0.5+Σ>0+|fee|/notional≤2%）替墙钟+confGate；方向轨原样不动。
- `openProbe` 消费面扩轨：carry∩Drillable 族 probe 开真仓小仓
  （执行成本实测供给——carryLiveGate 证据源），并发帽
  `lifecycle.carry.max_probe_open`=4；无演习产能族不入真仓面
  fail-closed。热键 `lifecycle.carry.*` 五件缺省不 fail-closed
  （验收守望非钱径硬闸先例）。

## 证据

- check: `go test ./internal/portfolio/lifecycle/ -run 'TestCarry|TestEvidenceClass|TestOpenProbeCarry'`
- result: 五案全绿——LB 必败序列收租轨照晋 probe+grid_spot 同序列
  仍拦（分轨选择性）；999h/999net 判据下真仓实证全链晋 live；
  并发帽满候选让位
- ref: O-70590 / internal/portfolio/lifecycle/carrytrack_test.go

## 反证条件

若某「收租」族实为预测命题伪装（如 funding-extreme-fade——方向
押注 funding 均值回归），其 EvidenceClass 应为 predictive 而非
carry；新增模板未入册=沿用方向轨判据面（fail-safe 不放宽），
误归轨须改册+补快照口径说明。

## 适用边界

分轨只裁生命周期晋级判据；开仓侧闸（entryCondition/lifetimeOK/
cellGate/shapeGate/演习凭据/并发帽）两轨同构不豁免。

O-99730 已落地族感知实收册（`execfam.CarryIncomeSpecOf`）：
carryLiveGate 样本=Legs 逐腿 kind 集（funding_settle/interest，
持仓中产样本）+Pos 平仓仓净额 kind 集（spot_buy/sell 对敲+
trade_pnl 收敛终值，state='closed' 才产样本——本金腿对敲自抵
防逐腿计数污染）；原生币腿按 md_ticks <ccy>-USDT 现价折 USD，
折不出 fail-closed。残余欠账如实注：perp_quarter_spread perp 腿
bill 归仓缺口（inst 键≠仓键→position_ref NULL）、DCD 息不可拆
分混 dcd_in、earn 停泊息 account 级 NULL——均为证据欠账方向
（偏阻不偏放），修复归各自归仓链票。

## 伴生量表（T-0332）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：语义口径裁定件非运行病灶——伴生探针=carry_exec_evidence/
  carry_probe_cap 拦词计数（rejects 注册表在案），复发观测走
  ops_esc/量表面非独立 gauge 表。
