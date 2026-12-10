---
schema_version: 2
id: okx-earn-deposit-three-leg-forensic
kind: method
risk: medium
status: verified
keywords: [transit, earn_deposit, OKX, 资金位置取证, transfer-state, clientId, Simple Earn, type75, type76, savings/balance, fin_venue_bill]
scope: [internal/ledger transit, OKX asset/earn 读面, 资金对账取证]
summary: OKX earn_deposit（trading→funding→Earn 两跳）资金位置取证三段实证——transfer-state 按 clientId 定划转真态 + asset/bills type75 订阅腿/type76 赎回腿对拍 + finance/savings/balance 在仓聚合交叉；单看余额聚合无法隔离单笔，单看 bills 缺在仓终证。反向周期（订阅后紧跟赎回+回拨）=钱已离开 Earn，dst=earn 判 stuck 是结构性必然非事故。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: [okx-asset-funding, okx-account, 生产取证]
evidence_refs:
  - type: task
    ref: O-99710（transit intent#61 earn_deposit 54.9187 USDT 资金位置取证——closed+venue 三段实证一致）
  - type: doc
    ref: internal/ledger/transit_venue_evidence.go（归因件——本取证是其上游真账核验）
  - type: server_fact
    ref: fin_transit_intent#61 closed dst_settled=54.91871434 evidence bills 23963052/23963053
---

## 事实/症状

transit intent#61（op=earn_deposit，trading→earn，54.91871434 USDT，
2026-12-09 07:28:20Z）账面 state=closed/evidence 在案，但需 venue
真账核验资金实际位置——「钱到底进 Earn 没有、有没有被赎回走」。

## 三段实证法（缺一不判）

1. **划转腿定态**：`GET /asset/transfer-state?type=0&ccy=USDT&clientId=<cid>`
   ——clientId 来自 fin_venue_bill raw.clientId（type=130「Received
   from trading account」行）。#61 实证：state=success、from=18→to=6、
   transId 在案。**clientId 方言**：transfer POST 体键=clientId
   （clTId 被静默吞——okx-asset-funding 卡在案）。
2. **Earn 进出腿对拍**：`/asset/bills`（镜像=fin_venue_bill 表直查）
   type=**75**=Simple Earn subscription（申购扣款）、type=**76**=
   redemption（赎回回款）。dst=earn 成立须 75 在案**且其后无 76
   对应该额赎回**——#61：75(-54.9187)@07:28:20 在案，其后窗内零 76。
3. **在仓终证**：`GET /finance/savings/balance` 遍历所有行找 ccy
   （首行序不定坑）——#61 实证 Earn USDT amt=7182.22 在仓，
   54.92 含于内。**聚合额不能隔离单笔**——须与②的腿对拍合取。

## 反向周期判式（#35/#41 实证）

earn_deposit 后紧跟 **76 赎回 +131 转出 +130 回 trading** 三连=
钱已完整离开 Earn 回交易户——dst=earn 侧永不 settled，intent
stuck=结构性必然（venue 真账如此）非状态机 bug。此类件归
「申购-赎回往返测试/主动回卷」语义，处置=确认是否为预期操作
（escalated 件归 COS 裁），**禁当异常补划转**。

## 边界

- `/finance/savings/order-history` 实测 **403 Forbidden**——readcred
  只读钥不覆盖该面；Earn 腿证据以 type75/76 bills+balance 聚合取，不猜端点。
- funding 户无 WS 推送——REST 活读唯此面（okx-asset-funding 卡）。
- 取证凭据走 readcred :8095 专口（dev 隧道 5545），禁落盘禁日志。
