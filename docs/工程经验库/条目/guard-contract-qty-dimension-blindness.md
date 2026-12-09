---
schema_version: 2
id: guard-contract-qty-dimension-blindness
title: guard 合约量纲失明——qty_base NULL 腿须 sz×ctVal 折 base+合约类谓词单源
kind: pitfall
risk: high
status: verified
keywords: [guard, dirline, dirFloating, bag, datedFUT, sz_unit, ctVal, legBaseQty, IsContractInst, 量纲]
scope: [internal/guard/dirline.go, internal/guard/bag.go, internal/guard/driftqty.go]
source: 工单O-70980（audit/1208-fengkong dc5dcc3fc RED 锚兑现；产线实证方向族 contract 腿 qty_base NULL）
---

## 事实/症状

两处独立失明，同根=合约腿量纲/路由未走单源判据：

1. `dirFloating` 直接 `sum(qty_base)`/`sum(qty_base×px)`——产线
   `sz_unit='contract'` 腿 `qty_base IS NULL`（audit 时 76/76，
   2026-12-09 复核在仓面仍 4/4 全 NULL）→ 方向族真仓 floating
   分量结构性为 0/让位，族级亏损熔断假阴。
2. `bag.go` 残袋/外结腿路由用 `IsSwapInst`（-SWAP 尾），而
   `sizing.go`/`emergency.go`/`driftqty.go` 已用
   `IsContractInst`（SWAP∪datedFUT -YYMMDD 尾）——datedFUT 腿
   误派 `SpotAvailBal`：张数当 base 币量估值挂账+读现货币余错面。

## 根因或策略解释

- 腿量纲判据已有单源 `legBaseQty`（driftqty.go）：qty_base>0 时
  contract 腿的 qty_base=实填张数须×ctVal；qty_base 缺时
  sz_unit=contract→sz×ctVal、base→sz、余=false 未消歧。dirline
  当年 SQL 聚合绕开了它，SQL 层做不了 ctVal 现读（Go 注入件）
  只能退化直读列=量纲盲。
- 合约类谓词同理：`IsContractInst` 是升件#52170 钦定单源，
  bag.go 两处漏改成平行件=同类对象一致性失败。

## 处置

- `dirFloating` 改逐腿 Go 聚合：`legSign`+`legBaseQty` 单源折
  base（signedQty=±qty，cost+=signedQty×px），map[(venue,inst)]
  聚合；腿量纲未消歧/px NULL→该 inst 整体 `bad` 让位+
  `dir_leg_px_missing` 计数（复用既有键——注释本就含 px/qty 缺）；
  mark 缺 `dir_mark_missing` 让位语义不变。
- `bag.go` bareBags/noteSettledLeg 两处 `IsSwapInst`→
  `IsContractInst`，与 sizing/emergency/driftqty 四面同源。
- 历史腿口径：qty_base NULL 合约腿按 sz×ctVal 折（sz=下单张数
  真源）；ctVal 现读缺=false→让位不虚构；无补账无迁移。

## 证据

- check: `TestDirFloatingContractQtyUsesCtVal`——10张×0.01=0.1
  ETH，entry100→mark80 → floating=-2 精确；`...CtValMissingYields`
  ——ctVal 缺席 floating=0+计数+1；`TestDatedFutBareBagContractRoute`
  ——BTC-USD-270326 走 ContractPos 不走 SpotAvailBal。
- check: prod 在仓面复核 contract 腿 qty_base NULL 4/4（失明面
  仍活）；go test ./internal/guard 95 passed。
- ref: fix/o70980-guardqty；audit/1208-fengkong@dc5dcc3fc RED 锚。

## 反证条件

- check: 若 datedFUT 腿在 venue 侧实为现货记账形态（张数语义
  不成立），IsContractInst 路由会误派 ContractPos——DatedFutRe
  谓词本身即 datedFUT 定义锚，语义错配须另票。
- falsifies_when: fin_order_leg 出现 sz_unit='contract' 但 sz
  非张数语义的写入径（写侧 sz 口径变更）。

## 适用边界

- 仅 guard 测量/路由面；下单/平仓 sz 语义不在本修（sizing.go
  closeWant 的 IsSwapInst 是「要张数」语义非路由谓词，未动）。
- mt5 CFD（IsCfdProtoVenue）与 cfd proto venue 判定独立维度，
  本修只对齐乐器名谓词维。
