---
schema_version: 2
id: aggregate-claim-needs-per-item-evidence
kind: pitfall
status: verified
risk: high
keywords: [净额, 单ref, 循环证据, 逐流明细, EarnFlowCheck, USDT申购, bill链, 申购时刻≠结算时刻]
scope: [internal/ledger/perfnav, OKX Earn, fin_venue_bill, lending-history]
immune_layer: [机制防呆]
summary: 汇总声明（净额+单证据ref）不等于逐项证据——N笔流压成一个数无法对拍回分量；须逐流 asset/ts/direction/qty/evidence_ref 五要素，净额仅派生+交叉校验。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: doc
    ref: internal/ledger/perfnav/earnrecon_flow.go
  - type: server_fact
    source: postgres
    query: SELECT bill 申购明细——118.90425409=ab-105943121050/1186(+52.67683134@02:18:05)+ab-105943122565/2699(+66.22742275@02:18:08)
    observed_at: 2026-12-10T09:16:54Z
source: O-99995 perfnav EarnFlowCheck（CTO 四轮②+五轮裁定——bea87285 驳回轮）
---

# 「净额+一个证据ref」不等于「逐项证据」（Earn 本金流闸实证）

**坑形**：`EarnFlowCheck{NetPrincipalFlow, FlowEvidenceRef}` 单
净额+单锚形态看似"已建模+有证据"，实则把 N 笔流压成一个数——
无法回答"哪笔流、何时、什么方向、证据在哪"；净额错一分全盘
错，且单 ref 无法对拍回任何一笔明细。同族病=嫌疑窗口自证
（median 自适应阈）——**汇总值不能自证其分量**。

**实证**：USDT epoch 后 amt 跳变 118.90425409=两笔同向申购
bill（52.67683134@02:18:05 + 66.22742275@02:18:08，bill_id
ab-1059431…/2699）；且申购 bill 时刻≠lending-history 结算行
时刻——amt 跳变在下一结算行才显形。按"净额"建模必然把流
时点错挂到结算行 ts 上。

**修法（逐流结构契约）**：
1. 每流五要素：asset（=目标币种一致性闸）/ts（流侧时点=bill
   时点非结算行时点）/direction(in|out)/qty(>0)/evidence_ref
   （billId/clientId 锚）——缺一=输入污染显式拒。
2. **净额仅派生**：Σin−Σout 机器算；可选 NetPrincipalFlow 字
   段只作交叉校验，≠派生值=矛盾显式拒；无明细只给净额=不充
   分证据显式拒。
3. 明细留痕随证据面落账（earn_recon jsonb 带 PrincipalFlows）
   ——审计可回放到单笔 bill。

**判读**：凡"N 项汇总成 1 个声明"的证据面，问——这个数能拆
回几笔明细？每笔有独立锚吗？汇总的时点语义和分量时点一致
吗？答不出=循环证据，fail-closed。
