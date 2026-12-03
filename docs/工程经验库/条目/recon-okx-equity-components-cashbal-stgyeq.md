---
schema_version: 2
id: recon-okx-equity-components-cashbal-stgyeq
kind: invariant
risk: high
status: verified
keywords: [ledger_diff_okx_USDT, OKX, cashBal, stgyEq, upl, eq, 账实差, 对账, 现金基, 策略权益, 浮盈噪声]
scope: [internal/ledger, cmd/core/venue_readers, reconview, ledger_diff_okx_USDT]
summary: OKX USDT 账实差先分解权益分量再定性——details[].eq=cashBal+upl+stgyEq；
  cashBal 不含 grid/strategy 占用权益，upl 又会随行情与快照滞后呼吸。把 cashBal
  当交易户全量=venue 可见策略钱被漏读；把 upl 滞差当真现金差=测量噪声。两侧必须
  同基，venue 可见的钱不得用豁免掩盖。
first_seen: 2026-12-02
last_verified: 2026-12-03
skills: [okx-account]
evidence_refs:
  - type: probe
    ref: "ops_event#58544/#58645：$2.72-$3.92 差分解为 upl 错位/波动噪声，现金侧残差约 $0.31"
  - type: probe
    ref: "ops_event#59385/#59394：固定 $101.68 差，2026-12-03 02:04:45 account 帧 eq=3163.244344=cashBal3053.791865+upl3.184094+stgyEq106.268384"
  - type: ticket
    ref: "工单#59431"
---

# OKX 对账先拆 eq 分量——cashBal 不是交易户全量

## 病灶形

`ledger_diff_okx_USDT` 复火时，表面都是「venue 交易户实存 vs 账本净额」，
但同窗两类根因完全不同：

1. **upl 测量错位/波动噪声**：账侧 mtm 快照与 venue positions 实读不在同一
   时点，浮盈差额会伪装成现金差。#58544 分解：账 mtm `-4.2694` vs venue 实读
   upl 约 `-1.8392`；剔 upl 后现金侧残差约 `$0.31`，低于 `$0.50` 容差。
2. **cashBal 口径漏读策略权益**：OKX account 帧 `details[]` 层满足
   `eq = cashBal + upl + stgyEq`（实盘帧：3163.244344 =
   3053.791865 + 3.184094 + 106.268384）。`cashBal` 只是现金余额，
   grid/strategy 占用或挂单/策略权益在 `stgyEq` 分量；把 venue 侧改读
   cashBal 后，固定 `$101.68` 差立即复火。

## 判据/免疫

- 定性前必先拆三段：**venue 现金分量 / upl 分量 / stgyEq 分量**，再选同基
  对拍。`eq`、`cashBal`、账本净额三者不是天然同义。
- 若差异随部署后几分钟内从长期静默转为固定额复火，先查**本次口径改动
  是否漏掉权益分量**；固定额≈stgyEq 是强信号。
- 若差异随行情/快照时间呼吸而现金侧不变量稳定，按 upl 测量噪声处理；
  但「噪声」结论必须附 venue REST positions/account 实读与现金侧残差，
  不许凭印象销。
- 业主簿记正确律：venue 可见的钱动必须入账。**stgyEq 类 venue 可见
  权益不得用豁免掩盖**；豁免只适用于 venue 不可见残差/费尘。

## 防点

对账工具/venue_reader 的测试夹具必须含 `eq=cashBal+upl+stgyEq` 帧：
- 改现金基时 venue 侧应读 `cashBal+stgyEq`（或等价 `eq-upl`，但须先核
 负债字段语义），漏 `stgyEq` 必红；
- upl 滞差案例须断言现金侧残差与浮盈噪声被分开报告，不得合并成单一
 「账实差」判词。
