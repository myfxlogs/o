---
id: watermark-delta-swallows-counter-reset
title: 高水位差分簿记吞复位负 delta——累计计数器归零重累=静默死簿
kind: pit
date: 2026-11-29
source: 工单O-46776（Earn earnings 高水位复位毒死——生产断流 8 天实证）
---

# 高水位簿记的复位盲区（earn_interest 断流案）

**坑形**：`internal/ledger/run.go` postInterest——venue 累计字段
（`/finance/savings/balance.earnings`）与 md_account_events 高水位行
比差，`cur-last<0.005 → continue`。该阈本意=「应计不足半分不入账」，
但**复位（venue 归零重累）产生的负 delta 同被阈吞掉**——高水位永不
更新，venue 侧重新累计须爬过旧水位才恢复簿记（本案 85.94→4.03，
按 ~$0.8/日需 ~100 天，断流 8 天≈$6.4 未簿全沉残差噪声）。

**判别**：累计计数器型读件（earnings/累计收益/序号）做差分簿记时，
「阈值跳过」必须先问**负 delta 的语义**——累计字段单调不减是 venue
契约假设，归零重累=兑付/清零类事件打破单调。凡 `cur-last<threshold`
continue 形，负值分支与「不足阈」分支被同一不等式合并=复位静默死。

**修法**：复位检测前置——`cur<last`（严格小于，负 delta 全域）→
水位重锚 cur、本拍不簿（复位=venue 已把应计兑付入资金户=transfer
守恒腿非新收入，已 accrue 息此前逐拍已簿=复位非损失）；重锚后
次拍 delta 自新水位正常累计。bootstrap `last==nil` 播种径不动。
透明化=log 行载新旧水位值（复位是业主动账正常果非异常，不落升件）。

**推广**：差分簿记三态必须显式分立——增量入账/不足阈跳过/复位重锚；
「单调递增假设」对 venue 外部字段永远要留复位逃逸口。对拍法：桩
cur<last→水位行被改+零 cashflow；cur>last→照簿；cur==last→跳过。

**关联**：与 O-46391 acct_transfer 面独立——160-163 产品腿与
earnings 水位是两个病不搭车；复位兑付腿的资金户侧守恒由
asset_bills acct_transfer 簿记面承接，本件只管息的 income 侧水位。
