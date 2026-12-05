---
id: exempt-all-or-nothing-starves-organ
title: 豁免判据「全有全无」把 $9k 闲余饿死 13 天——量扣制替代全段豁免+功能活性须落账才可判（O-69400）
kind: pit
date: 2026-12-05
source: 工单O-69400 功能活性神经层——earn 梯链病死 13 天无人知（业主令「死了无人知需要根修」）
---

# 「有仓=全段不扫」是把判据武器化成死锁（O-40829 判据②过宽根修）

**病灶**：O-40829 意向豁免判据②「本 venue 在持仓→sweepIdle 全段让位」
——判据源对（venue 域限定防他仓连坐）但**量纲错**：仓抵押物需要的是
保证金非全额闲余，$350 名义仓把 $9328 闲余（阈 $25）整段饿死。
worker 30s 机械搏动不止、skip 计数器族（sweep_intent_exempt 等）只在
进程内空转不落账——**静默不可读=病死饿死不可辨**，earn_deposit
决策行断档数日无人知（fin_cashflow earn_in/out 自 T-0060 停写，
「末次 earn 现金流」信号本身是假死因——真凭据=fin_risk_decision
op='earn_deposit' 行史）。

**修法（量扣制替代全有全无）**：判据②从 exempt 名单摘除，改
`positionCover()`=Σnotional_usd（1x 满杠杆保守上界，实际保证金≤名义，
方向 fail-safe）入 sweepable 截量：`sweepable=idle−floor−cover`；
让位真因三源分键落账（below_line:position_cover/collateral_reserve/
threshold + sweep_position_cover 计数门）。funding 户闲资不充抵押物
不受截量（funding→earn 单跳不过 trading 保证金面）。

**推广一（判据设计律）**：「有 X→全让位」型豁免必须过量纲审——
X 的占用是**部分**还是**全部**？部分占用用扣减不用豁免；读不出
量=fail-closed 让位（cover 读败不动钱）但要留可判读的让位因。

**推广二（静默=死）**：进程内计数器（rejects 门/skip 族）不落账=
功能黑盒。经济器官标准件=拍聚合 digest 行落 ops_event 量表
（≥1h 防噪声）：beats/moves/attempts/above_thr/idle/thr/skips
分布+verdict∈{action,action_fail,warrant,starved} 三态机读——
有据饥饿=warrant 健康，零正当让位+断链故障=starved 功能死。
形态一般化=契约即形：任一经济器官产同构 JSON 帧+登记册
func_ticket 即入功能活性判读（nerve census vital=搏动∧(行动∨
有据饥饿)，两断=fdead 死因F→crit 升件）。

**反证条件**：positionCover 高估致误截（杠杆>1x 时名义>实际保证金
→少扫不多扫=安全向）；funding 户直购在持仓期恢复=有意变更
（funding 闲资不充抵押物的裁定在案）。

**证据**：`internal/earn/digest.go`+`intent.go positionCover`；
`internal/portfolio/hunger/nervecensus.go funcVital`；回归
`intent_test.go`/`digest_test.go`/`nervepulse_test.go` 桩谱全绿。
