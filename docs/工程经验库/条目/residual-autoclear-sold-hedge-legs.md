---
schema_version: 2
id: residual-autoclear-sold-hedge-legs
title: 自动清杂币钱径误卖对冲腿基币——判不准即动钱的末路形
kind: pitfall
risk: high
status: verified
keywords: [残币, 杂币清仓, residual_clear, 对冲腿, OKB, SATS, 误卖, fail-closed, O-71060, T-0439]
scope: [internal/earn/residual.go, internal/earn/residual_clear.go, internal/earn/residual_halt.go, internal/earn/worker.go, cmd/core/main.go, cmd/core/earnclear.go, internal/earn/residual_test.go]
mech: [mech#判不准动钱]
immune_layer: [机制防呆]
summary: earn 残币面自动市价清仓把对冲腿现货腿基币 OKB/SATS 当杂币卖出——破套致损；根因=「FundCcy/豁免/在飞窗」三重判据皆为启发式，任何一处漏认（账本滞后/venue 异常/腿归属不确定）即把策略腿币当杂币市价清；业主令永久下线——清仓钱径物理删除（Clearer/ClearLeg/ClearResult/AttachClearer/okxClearer 全拆），只留只读「杂币敞口」升件请业主人工核实/手动处理
first_seen: 2026-12-08
last_verified: 2026-12-09
skills: []
scenes: [earn残币处置, 对冲腿保护, fail-closed钱径, 危险自动化下线]
evidence_refs:
  - type: ticket
    ref: O-71060
  - type: ticket
    ref: T-0439
---

## 案情

2026-12-08 夜：earn Worker `sweepResidual` 把交易户逐币余量中白名单外
币种按「杂币」自动市价清成 USDT（`clearResidual`→`okxClearer`→
`execution.OkxExecutor.Place`）。其中 **OKB/SATS 实为在持对冲仓的现货腿
基币**——被误卖后对冲结构破套产生实损。业主令：永久取消清杂币自动
功能，要清的人工在 app 清。

## 根因

三重判据全是**启发式而非证明**：

1. `fundCcy`（ledger.FundCcy 在持腿基币集）——账本滞后于 venue 成交
   即漏认（fin_position 未落行窗内 FundCcy 不含新腿币）；
2. `coinInFlight`/`residualExempted`——各自覆盖一窗，组合仍有缝；
3. 估值/无价分支——usd=0 走保守侧照清，恰是「最不确定时最敢动钱」。

「宁可多判一拍不盲免」的豁免哲学对**减噪面**成立，对**钱径动作**不成立
——判不准时正确动作是**不动钱只报信**，不是「保守侧清掉」。

## 处置（O-71060）

物理下线非配置关闭：

- 删 `ClearLeg/ClearResult/Clearer/AttachClearer`（earn 自有缝型）、
  `clearResidual/afterClear/escalateClearFail/exemptResidual`（执行面
  全套）、`cmd/core/earnclear.go`（okxClearer 适配件）、
  `cmd/core/main.go` 装配行、`Worker.clr` 字段；
- `sweepResidual` 白名单外分支只剩 `exposureEscalated`——ops_event
  「杂币敞口」+Alert 文案=「请业主人工核实/手动处理」；
- `earn.residual_clear_halted` 停摆键保留为额外保险（仍闸整拍含
  停泊），但不再是主开关——代码路径本身已无下单能力；
- 读面保留：`residualExempted`（豁免册跳过）、`persistCustody`
  （粉尘托管标）、`parkWhitelisted`（白名单币 Earn 停泊——非杂币、
  非清仓语义）；
- `internal/ledger/funding/ingest_quote.go` 的 residual_clear clOrdId
  判别**保留**——历史 decision 行对账仍需要。

## 教训

- **自动化钱径的正确默认=判不准不动钱**。检测/告警/工单可以全自动，
  凡触达 venue 写径的分支，其判据必须是**证明**（账实一致实证）而非
  **推断**（集合推导+窗口豁免）。
- 「清理残留」类 janitor 逻辑天然敌对在持仓——凡「扫到就处理」的环，
  处理对象必须先证明与策略持仓无交集，且证明失败时动作=报信非动手。
- 下线危险径选**物理删除**而非开关——配置键会被忘置/误置，代码不存在
  才是终态（`residual_clear_halted` 留作保险但代码已无可停之物）。
