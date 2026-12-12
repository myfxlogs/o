---
id: pnl-caliber-subtractive-leak-family
title: 净产口径减法定义漏项族——「正向归因」律（证得出才计策略）
kind: pit
date: 2026-12-01
source: 工单O-52775（减法口径三次漏项史：演习费#20797→TRX转换费-10.05→对冲费-1.64）
---

# 减法口径=漏项永动机（fin_pnl_net 三次实证）

**坑形**：把「策略净产」定义成「六损益 kind 全收，再减已知例外」——
每出现一种新的非策略活动，其成本就自动漏进策略净产，直到有人手工
发现。三次实证：①演习格真钱自测成本把 death_factor 打到 0.1
（ops_event#20797③）；②账外资产转换腿按判别式不计业绩，但其手续费
照计（TRX 清仓费 -10.05 一笔占 30d 净 -28.23 的 36%）；③挖矿库存
对冲空腿（clOrdId=hdge*）的开仓费/资金费计入策略净产，其后已实现
盈亏也将以 position_ref NULL 行漏入。该口径是死刑梯度/年化/饿探/
自观账/盈利报告共同输入——量尺被非策略项左右。

**修法（正向归因律）**：行集判别式不动，加 `bucket` 列按序证
「属于谁」——position_ref→策略/演习；clOrdId 回指 order_leg→经
execution.strategy_ref 归策略/演习；hdge 前缀/对冲 inst funding→
对冲；bot tag→bot；SPOT 账单→金库；证不出→unattributed 显形
（7d |Σ|>1USD 升件，新漏项族从此显形而非静默计入）。判据面吃
strategy 桶，账房面对账/归因吃全桶——两口径同源一个带 bucket 的
视图，**禁各消费面自抄 kind 集**。

**判别**：损益口径出现「先全收再例外」的 WHERE 集，或「净=Σ 已知
项」的求和式——减法定义一律有漏项债；改写前先问「新活动面出来时
谁替我把它的费归出策略」——无人=设计错。

**推广**：所有「全量收→减例外」的归属口径同病（风险敞口/成本归集/
喂料行集）；「未释/残差」桶不是归宿——成本进了残差=账面闹鬼升件
狼来了。正向归因+显名桶+阈上升件=漏项显形三件套。

**复发实例（2026-12-11 O-71190）**：本律颁后仍有消费面自抄
kind 集——report.go 周/月报 strategy_net 直抄
`kind IN('trade_pnl','funding_settle','fee')` 减法子集，未读
fin_pnl_net 桶：无归因 fee（position_ref NULL）被改名策略收益
（周报 strategy_net=822.19 vs 同窗 fin_pnl_net=59.55，
unattributed 764.30 被吞）。正向归因律的消费面巡查不能只靠
立法时点——凡新增损益口径消费面，grep `kind IN` 自查是否绕开
fin_pnl_net/fin_pnl_bucket 单源。
