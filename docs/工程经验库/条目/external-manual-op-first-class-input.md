---
id: external-manual-op-first-class-input
title: 外部手动操作=一等输入非异常——ledger_diff 归因环契形（O-70340）
kind: contract
date: 2026-12-07
source: 工单O-70340——实证#75723 $758.13 账实差挂 17h+ 无人销案（业主手动平 BTCUSDT-swap 空单 realized+$758.13，bills ingest 19s 后已自动簿记，差额数值早闭合信号却挂账等人肉归因）
---

# 外部手动操作归因环——venue 流水是消化面不是异常源：置信分级+fail-safe 方向钉死

**病灶根因**：业主 venue 侧手动操作（红线区操作权在业主）是常态
一等输入——venue 流水有一等记录（OKX /account/bills→
fin_venue_bill、MT5 OrderHistory deal→fin_cashflow mt5_deal、
OKX 册外仓→fin_external_position、MT5 手动仓→
fin_venue_position），但系统对「账实差=外部手动操作」无消化环：
ledger_diff 正确报差→升件挂账→等外席人肉归因。差额数值可能
早已闭合（ingest 自动簿记），信号却因无人认领挂 17h+。

**契形（现行法）**：`internal/ledger/manual_recon*.go`——
manualReconSweepLogged 挂 run.go scan 尾段（10min 节流自持，
败=计数+WARN 不挡对账径），未销 ledger_diff 升件逐件评估：

- **证据三源**：fin_cashflow 窗内外部流（bill_id/ord_id 经
  fin_venue_bill.raw 溯源）∪ fin_external_position/fin_venue_position
  仓位位移 ∪ fin_venue_bill 未投影集（pnl/fee 非零无 cashflow
  投影=ingest 缺口嫌疑——**自动补账禁**，ingest 写径归 funding
  域，本环只显形）。
- **O 排除双闸**（SQL 层）：position_ref 非空=已归仓 O 仓；
  OKX bill clOrdId 命中 fin_order_leg/fin_risk_decision=O 自执行。
  MT5 deal 腿额外须 fin_venue_position 手动仓同账户 ±15min+额
  互证才计 manual——归仓失败的 O deal 无仓实证=不入和。
- **置信分级**：attributed 唯一硬条件=本位键（USDT/USD）∧
  升件 note 机读段符号差可解（venue 现读−账本净）∧未投影账单零
  ∧恰一账户 manual 流和≈signedDiff（tol=max(1,|signed|×0.2%)）∧
  构成类属明（manual_close/transfer/mixed——unknown 不算候选）。
- **fail-safe 方向钉死**：歧义/多账户候选/额不配/非本位键/超时
  →escalated 留审**禁强行归因**——假账比不补更糟；证据未至
  →pending 候下拍（同 sig 不重复落行，新证据=新 sig 自然进评）。
- **销案引证**：attributed 同拍 ops_event 记事行引「升件#id」
  （deskOrphanResolve 先例形——处置为 sem_matrix 闸事件探测席
  不在白名单，记事=探测席自账合法形）；引证闸=已引不重复销。
- **判定账**：fin_manual_recon append-only 每评估一行——
  pending→attributed/escalated 推进留痕不改写，evidence jsonb
  载 flows/positions/unbooked 全量 bill_id/deal 票/仓 id 可溯。

**推广判据**：

- 「报差」≠「消化差」——告警面（升件）与归因面（判定账+销案）
  是两件事；凡「正确报了但没人认领」的信号都要问：消化环在哪？
  没有=病灶不是告警太多是归因缺位。
- 归因判据**唯一硬条件必须可机检**——「像是手动操作」不算证据，
  「流和≈符号差∧单账户∧构成明∧O 双闸排」才算。置信不足的方向
  永远是留审非硬归（fail-safe 方向不可反——钱径铁律）。
- venue 流水（bills/deals/positions）是**一等证据源**——凡 venue
  有原生流水面的差异归因，先查流水再归人；人肉归因=流水面没接上。

**反证条件**：若出现归因误判实证（O 自执行流混入和判 attributed），
双闸谓词须收紧复审；qty 非本位键归因面落地后 non-base 分支退役。
