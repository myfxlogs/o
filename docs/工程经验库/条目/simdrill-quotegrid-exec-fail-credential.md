---
schema_version: 2
id: simdrill-quotegrid-exec-fail-credential
kind: pitfall
risk: high
status: verified
keywords: [fin_exec_drill, simdrill, TgtQuote, spotQuoteSz, lotSz, "51005", venue_err, 执行拒, 凭据未落, 毕业闸, O-71130]
scope: [internal/trading/simdrill/drill.go, internal/trading/simdrill/drill_dir.go, internal/trading/simdrill/drill_cfd.go, internal/trading/simdrill/matrix_legs.go, fin_exec_drill, fin_order_leg]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 单钻现货TgtQuote腿裸half未走spotQuoteSz网格对齐——小数lotSz品种造人造51005假拒；且runner.Execute拒径return error不落fin_exec_drill=毕业闸盲区；修法=复用matrix同件对齐helper+执行定态拒全径落verdict=fail凭据载venue_err_*
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [exec_drill, probe毕业, 演习凭据, venue拒单]
evidence_refs:
  - type: ticket
    ref: O-71130
  - type: doc
    ref: fin_execution#1858
  - type: doc
    ref: fin_order_leg#1026
  - type: doc
    ref: internal/trading/simdrill/drill.go
---

## 事实/症状

2026-12-09 kill_switch 复位后对 #288659/#288755 单钻：stdout=`演习开仓执行败: leg1: state=absent`，但 fin_execution#1858/#1859 与 fin_order_leg#1026/#1027 已载真实 venue 拒码 `51005 量...不落lotSz 0.0001网格`；fin_exec_drill **零新行**——毕业闸只见陈旧 death_gradient 凭据（#293/#294），O-82061 后真实状态不可验。

## 根因或策略解释

两环同缺：
1. **人造 51005**：单钻 `Drill.Run` funding 腿构直接 `Sz=trimFloat(half)` 作 TgtQuote 委托额；simvenue vetGrid 判 `q=sz/px` 须落 lotSz 网格——裸 half 在小数 lotSz 品种（OKB lotSz=0.0001 族）下 q 恒不落格=结构性假拒。matrix 径早有 `spotQuoteSz`（floor 到格内最大额）对齐件，单钻未复用=两径公式漂移。
2. **凭据盲区**：`leggedDrill`（funding/basis 共用体）与 dir/cfd 单腿径 `runner.Execute*` 败径 `return error`——venue/execution 定态拒（51005/51001/51003、leg failed、partial/unknown）不落 fin_exec_drill，与 matrix_exec.go:126-131「Execute err→verdict=fail」语义分裂；O-97417 只补了 risk.Gate 闸拒面，venue 层拒仍在盲区。

## 处置

- `Drill.Run` 现货 TgtQuote 腿 `Sz=trimFloat(spotQuoteSz(half, spotInst.Px, spotInst.LotSz))`——matrix_legs.go 单源 helper 复用，禁复制公式；Notional 声明值不变（hedge_band 对齐律不受影响），实成略低如实。
- 全单钻 Execute 拒径（legged/dir/cfd 三处）统一：`verdict=fail`+`d.fail` 升件+`execRejectDetail` 装配 detail（exec=#N+逐腿 leg_no/inst/state/clOrdId/venue_err_code/msg）→`writeDrill` 落 fin_exec_drill——matrix/闸拒同事件语义。
- 分型律：execID>0=venue 腿拒（exec 行先立后腿拒）；execID<=0=前置拒/机械面（令牌/live_switch/exec 行写败）detail 标注「非 venue 腿拒」——真机械败（DB 不可写/策略事实读不到/凭据落账败）仍 error 不混。

## 证据

- check: `TestDrillFundingQuoteGridAlign`——OKB 仿真件（px=3.7 lotSz=0.001）裸 half 会造 q=6.756756… 不落格，对齐后全径 pass 且腿量恰落 lotSz 整数倍
- check: `TestDrillOpenRejectedLegReceipt`——直造 leggedDrill 注入修前同款裸 half 腿（lotSz=3 破网格）→verdict=fail+fin_exec_drill detail 载 51005/exec=#/venue_err=+leg 行 venue_err_code=51005
- check: `TestDrillPartialFillOpenAck`——partial 开仓=定态失败落 fail 凭据非 error
- ref: O-71130 commit（fix/o71130-drillquote）

## 反证条件

- check: 生产部署后重跑 #288659/#288755 单钻仍现「演习开仓执行败」error 空转无 fin_exec_drill 新行
- falsifies_when: 小数 lotSz 品种单钻仍产人造 51005（对齐 helper 被绕过/公式漂移），或 venue 拒径回退 error 无凭据

## 适用边界

单钻 funding/basis/dir/cfd 全 Execute 拒径覆（grid/dcd 无 runner.Execute 面已各有凭据径）；matrix 径本已正确未动。spotQuoteSz 只管 TgtQuote 现货腿——合约腿量自 lotSz 派生恒在格。close 侧 venue 拒走 recon 四锚→verdict=fail 既有径不在本修范围。

## 伴生量表（T-0332 强制）

- gauge_name: simdrill_exec_reject_no_credential
- class: 谱系待归
- query: SELECT count(*) FROM fin_execution e JOIN fin_strategy s ON s.id=e.strategy_ref AND s.template_ref='simdrill' WHERE e.state='failed' AND e.inst_id NOT LIKE '%+%' AND e.created_at>now()-interval '7 days' AND EXISTS (SELECT 1 FROM fin_order_leg l WHERE l.execution_id=e.id AND l.venue_err_code<>'') AND NOT EXISTS (SELECT 1 FROM fin_exec_drill d WHERE d.detail LIKE '%exec=#'||e.id||'%')
- threshold: 0（复发=venue 拒仍 error 空转实证）
