---
schema_version: 2
id: order-time-state-impersonates-decision-time
kind: pitfall
status: verified
keywords: [fin_position, reason_kv, 决策时点, 提案退役, eval指纹闸, signal_age, 下单前重验, dir_perp_mom, FOMC宏观窗]
risk: high
source: 工单O-99830——dir_perp_mom FOMC±120min窗内延开案：仓落账时评估已陈、提案已退役，reason_kv 只载外键无法自证决策依据
---

# 下单时点状态冒充决策时点状态——eval 指纹闸致「活信号」与「活提案」脱钩，开仓前必须重验+落证据快照

## 判式

lifecycle 判词链（entryCondition/闸）到 venue 下单之间存在窗口；
两件事会在此窗口内悄悄翻篇而下游无感：

1. **提案退役**：`fin_proposal` 的 armed→retired 由独立生命周期拍
   推进（armed_ttl/stale 等），entryCondition 读的是 eval verdict
   不是提案态——eval 仍 proposed≠提案仍有效；
2. **信号超龄**：onset 族 `signal_age_bars+onset_max_age_bars` 是
   eval 时点快照，年龄随新确认棒单调增长，决策时点合规≠下单时点合规。

且 `fin_opp_eval` 有**指纹闸**（verdict+net_apr 未变跳 INSERT 复用行）
——臂在新棒上重估过、信念未迁时 eval 行不更新，`ts`/`last_bar_ts`
停在旧值。**不能用「eval 行新不新」推断「信号验没验过新棒」**——
判据面缺失时按族判据字段（signal_age_*/onset_max_*）重算年龄，
或承认不可测走 fail-closed 延评。

## 实证（O-99830）

12-09 FOMC 19:00±120min 宏观窗把 dir_perp_mom probe 开仓延到 21:00 后；
窗内提案 armed_ttl 退役、eval 指纹复用行仍 proposed——entryCondition
放行、gate/腿构全过、ExecuteDir 真单成交。仓落账 reason_kv 只有
proposal_ref 外键，事后无法自证「开仓时提案已死」。

## 修法（三件套，缺一不可）

- **下单前重验**（`cmd/core/exec_reverify.go`，hedgeOpener.Open 顶闸）：
  ⓪`exec.open_freeze` 模板冻结名单（**逗号分隔字符串**——DMSet
  标量闸拒 jsonb 数组，O-99840 根修；`exec.*` dm 域 glob 已覆盖
  =dmconfig 可写热更）命中 spec.Template=全态拒开
  （live/probe 同拒——冻结非单策略态判据；Open 仅 open 径平仓
  天然豁免；键缺席 fail-open=opt-in 急闸）；**dcdexec.Open 同闸**
  （`internal/trading/dcdexec/freeze.go` pool 直读 app_config——
  CTO 02:38 裁定②：tier2 DCD 开仓径同效覆盖，名单缺/坏/读败
  fail-open 同律）；
  probe 策略 proposal_ref 指针提案须 `fin_proposed|fin_armed`；
  **信号年龄闸全 lifecycle 态执行**（CTO 02:38 裁定①——live 态
  陈旧方向信号不得借态豁免；eval 行缺/onset 字段缺=族不参判
  自然放行，funding-hedge 零误伤）；任一不满足=err 延评；
  读败 fail-closed；**live 策略提案面不参判**（proposal_ref=
  retired 是晋升后正常生命周期——全活策略皆然，误伤=破坏
  收租复开径）。
- **freshness 口径钉死=棒数非壁钟**（CTO 2026-12-10 口径令）：
  `onset_max_age_bars` 是**棒数口径**——age_now=eval 时
  signal_age_bars + last_bar_ts 后**确认**棒数（confirm=false
  在途棒不计：AEON 案 29.5h 壁钟/0 新确认棒=零新信息不超界；
  棒=日频动量的信息量子）。壁钟上限**不另设 eval.ts 闸**——
  结构性承载：armed 提案恒在 `lifecycle.armed_ttl_h=4h` 窗内
  （超龄即 armed_ttl_expired 退役→提案活性闸拒），fin_proposed
  由 `proposal_stale_ttl_h=24h` 承，eval.ts>72h 上游
  entryCondition 兜底；eval.ts 墙钟闸=误伤面（指纹闸复用行下
  eval.ts 可合法偏老——臂已在新棒重估信念未迁跳 INSERT，
  「证据行旧」≠「信号未验」）。
- **平仓归因补链**（`internal/guard/closeattr.go`——enrichCloseFacts
  markClosed 单点全平仓径汇 + captureCloseMark 前置捕获）：
  `retire_reason` 载 fin_strategy_transition 最新 retired 行原词
  （invalid_entry_expired_proposal 判据码机器可读透传，
  strategy_retired 触发词不再是归因终点）；`entry/close_px_vwap`=
  fin_order_leg filled 腿**按仓 inst 过滤的 qty_base∥sz 加权**
  vwap（跨 inst 不混算）；`close_decision_mark_px/ts/src`=
  legset.MarkPx 单源（ticks∪mark_index）——**滑点=close_vwap 对
  决策时点 mark，开平价差=实现盈亏分量非滑点**。
  **捕获时点钉死**：mark 必须在 ExecuteClose/ExecuteEmergency
  **前**捕（tend 闸+定量全过 intent 即发点 / emergencyExit spec
  定稿点），markClosed 只透传不重读——成交后 MarkPx 读到的是
  现值非决策基准=滑点语义假；捕获败显式 null+missing=true。
  facts 平铺进 reason_kv.close 与 ops_decision payload 双面同见，
  缺位不虚构。
- **决策时点证据快照**：lifecycle 在判词链全过、r.op.Open 前组装
  `OpenSpec.EvidenceSnap`（eval 原文 evidence 全载+提案态+entryCondition
  判词原词+宏观窗判词/当日事件清单）→ Intent/dcdexec.Spec 透传 →
  `posreason.WithDecisionEvidence` 并入 `reason_kv.decision_evidence`；
  快照组败/坏 JSON 不阻钱径（归因面不阻律）。
- **四落位点全覆盖**：execution dirleg/flow + margin_open + dcdexec
  的 fin_position INSERT 同位并入——只修单腿径=双腿/保证金/DCD
  开仓仍裸奔。

## 推广

- 「判词过了」≠「执行时条件还成立」——凡 lifecycle→execution 有
  异步窗口的授权链（提案/凭据/信号龄），执行层末检必须重验时点态，
  不能拿决策时点快照冒充；
- reason_kv 类归因载荷：外键（proposal_ref/eval_id）是索引用途，
  审计自证须落**时点值快照**（state/verdict/判词原词/事件清单）；
- blast radius 判式：新闸先问「这条判据在存量合法流量上是否恒真」——
  live 策略 proposal_ref=retired 是设计内常态，probe-only 判据
  误套 live 径=全线停摆。
