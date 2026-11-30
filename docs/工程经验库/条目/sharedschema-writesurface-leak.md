---
schema_version: 2
id: sharedschema-writesurface-table-must-register
kind: pitfall
risk: medium
status: verified
keywords: [testutil ShareMain, SeedRestore, 跨测渗漏, fin_partner_payable, O-50409]
scope: [cmd/core, 测试基建]
summary: ShareMain 共享 schema 下未入 SeedRestore/Reset 的写面表跨测
  渗漏——新表被测写入须登记清表单否则邻测读到前测残行。
source: 工单O-50409（fin_partner_payable 未登记→Anchor 测应付
  0.001 漏进 DCIFilter/Heartbeat/ZeroWrites 三测，pay=0.011 实证）
---

# 共享 schema 写面表漏登记=跨测渗漏——新表必入清表单

## 病灶形

`testutil.ShareMain` 包级共享 schema：每测 `Pool(t)` 只对
`ShareSpec.SeedRestore`/`Reset` 清单内表做定向清表还原。**清单外
表的测试写入跨测存活**——表现为「单测绿、同包连跑红」的序敏感
flaky（单跑 schema 恰好干净，全谱跑前测残行漏入）。

O-50409 实证：`fin_partner_payable`（fin_0284 新表）未入
cmd/core SeedRestore——Anchor 测 seed 0.001 应付，DCIFilter 测
期望 payable=0 实得 0.001（inv 0.002→0.001 假红）；ZeroWrites
实得 pay=0.011=自种0.01+漏入0.001 双证。

## 修法

- 包内测试新写任何表→该表必入 `ShareSpec.SeedRestore`（有迁移
  种子）或 `Reset`（无种子 DELETE 单）——漏列=跨测渗漏，shared.go
  头注早有警示但登记是手工纪律。
- 排查序：单测绿+连跑红→先疑共享 schema 残留，再疑逻辑；
  `t.Log` 打出读面中间值（本案 pay=0.011 直接现形双源叠加）。
