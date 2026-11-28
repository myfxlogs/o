---
schema_version: 2
id: simdrill-pos-warden-scope
kind: pitfall
risk: critical
status: verified
keywords: [simdrill, 演习仓, warden, fin_position, 幻影触发, 净额轧平, dir_take_profit, 外结, orphaned]
scope: [internal/guard, internal/trading/simdrill, cmd/core/venue_pos_beat, okx, net模式]
summary: 演习仓行写进共享 fin_position——生产 warden 全表扫无族滤，幻影盈利触发 dir_take_profit，按 venue ContractPos 发真单把活仓轧平；根修=扫描域双向隔离+venue-flat 外结翻牌。
first_seen: 2026-11-28
last_verified: 2026-11-29
skills: [code-audit, okx-exec]
evidence_refs:
  - type: server_fact
    source: postgres
    query: SELECT id,trigger_kind,attempts FROM fin_guard_close WHERE position_id=167; SELECT id,cl_ord_id,state FROM fin_execution WHERE id=1393
    observed_at: 2026-11-28T16:20:00Z
  - type: doc
    ref: internal/guard/guard.go:124
  - type: doc
    ref: cmd/core/venue_pos_beat.go:128
---

## 事实/症状

2026-11-28 15:35Z：simdrill 演习仓 pos167 落生产 `fin_position` state=open
（sim 腿 px=2717 注入价 vs 实价 ~2.99）。生产 warden `scanOnce` 全表扫
`state<>'closed'` 无族滤捞起它 → evaluate 算幻影暴利 → `dir_take_profit`
触发 → `sizedCloseLegs` 读 venue `ContractPos(CRML-USDT-SWAP)=-16`（真探针
pos151 的仓）→ 发真单 `clOrdId=ph1393x1x37152`（ordId
4139870056228319233，3 fills sz 7+7+2=16，posBal=0）**把活探针仓轧平**。
pos167 自记 closed 逃逸；pos151 实现盈亏已入 bill 守恒径但 state 晾 open
7h+ 无人收编（venue-flat 无探测径）。同拍 pos166 CNPY 演习仓逃逸仅因
ContractPos=0 无外结腿可平——时运非免疫。

## 根因或策略解释

双病灶同源「域未分」：

1. **哨戒域污染**：`p.state<>'closed'` 模式在 4 处（scanOnce 主批 /
   emergencyScan / ddline 卡死计数+续平 / loopProbe FSM orphan UPDATE）
   均未滤演习族。`dirline.go` 闸域早有先例 `template_ref NOT LIKE
   'simdrill%'`——闸域免疫，照护域漏了。
2. **尺码信任错位**：幻影仓的平仓量不看自己腿（sim 注入价），看 venue
   实读净仓——net 模式下「按 venue 平」必然轧到同住一乐器的真仓。
3. **外结盲**：venue 实仓归零（外部平/清算/被轧）后，仓行 state 无任何
   翻牌径——bill 守恒径管钱不管态，FSM 对账只看 execution 终态。

## 处置

双向隔离 + 外结翻牌（根修，非症状补丁）：

- `Warden.onlyStrat` + `posScope(joinedStrat)` 统一谓词：生产域
  （onlyStrat=0）滤 `simdrill%`；scoped 域（>0）只照护己 strategy。
- 账户级全局扫（ddScan/dirScan/emergencyScan）限 `onlyStrat==0`——
  专仓哨戒不评他仓不触账户闸。
- 6 处 simdrill NewWarden 全部 `.OnlyStrategy(drillStrat)`。
- `venuePosBeat` 挂 `venueFlatOrphans`：O 在持 SWAP 乐器 venue 实读零仓
  → `orphaned`+ops_event 载明。**连拍确认**（flatSeen 跨拍态——空枚举
  「真平∨瞬读毛刺」不可分，单拍不翻）；90s 开仓宽限；**同 inst 多开
  仓行免翻**（对敲净额=0 边例不误杀，复审观察②）；simdrill/非 SWAP
  免评。
- loopProbe 三段同滤（首版漏滞留扫+reconcile——suspendOpen=策略开仓
  权熔断，漏滤则 scoped 域跨域熔断生产策略，审计驳回实证；posScope
  NOT IN 形对 strategy_ref NULL 行=保护向偏严,JOIN 形随仓扫——
  现网 0 行潜伏注记,观察③）。

## 证据

- check: `go test ./internal/guard -run Drill`（锚①生产域滤演习零触；
  锚②scoped warden 只平己仓）+ `go test ./cmd/core -run VenueFlat`
  （flat→orphaned；simdrill/实持/宽限/非SWAP 四免翻）
- result: 全绿（真 PG 实测）
- ref: 生产事件链 fin_guard_close#pos167 trigger=dir_take_profit /
  fin_execution#1393 cl_ord_id=ph1393x1x37152 / bill posBal=0

## 反证条件

- check: 部署后 simdrill 演习拍，查 fin_guard_close 是否再出现
  trigger 指向演习仓行
- falsifies_when: 演习仓再次触发生产 warden 平仓执行（fx calls>0 或
  guard_close 行）= 隔离失效

## 适用边界

净额 venue（okx net 模式）下「按 venue 尺码平」的杀伤面最大；逐仓模式
（isolated posSide long/short）同理但误伤面减半。滤键 `simdrill%` 是族
约定——新演习族不走此前缀=不免疫（登记纪律在 dirline 先例同辙）。

## 伴生量表

- gauge_name: drill-pollution
- class: 仓面
- query: `SELECT count(*) FROM fin_position p JOIN fin_strategy s ON s.id=p.strategy_ref WHERE s.template_ref LIKE 'simdrill%' AND p.state<>'closed'`
- threshold: >0 且持续>1拍=演习仓未自清/隔离失效（演习仓正常生命周期秒级闭合）
