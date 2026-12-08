---
schema_version: 2
id: venue-enum-state-census-gap
kind: pitfall
risk: high
status: verified
keywords: [order-status, INITIAL, 未载映射, ExecState, dcd, ambiguous, venue枚举, 全谱普查, fin_execution, fin_position]
scope: [internal/trading/dcdexec, OKX finance/sfp/dcd order-status, fin_execution 状态映射]
mech: [名册盲]
immune_layer: [机制防呆]
summary: venue 状态枚举映射只载观测子集非全集——OKX DCD order-status 七态词表漏 INITIAL（新单受理即返真形），三笔真成交 $450 全判歧态+仓行回滚=venue 持仓账外孤儿；枚举映射必须对文档/SDK 全谱普查，输入归一大小写 dialect
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: ticket
    ref: O-70670
  - type: doc
    ref: internal/trading/dcdexec/dcdexec_mark.go
  - type: position
    ref: fin_execution 1758/1759/1767 ambiguous「order-status 态 "INITIAL" 未载映射表」
---

## 事实/症状

tier2 首批真 DCD 开仓三连（ETH-USDT-261218-1330-P / BTC-USDT-261211-43500-P
/ PUMP-USDT-261210-0.00215-P，各 $450）venue 侧 order-history 实证
state=LIVE 持仓在案，fin_execution 却全标 ambiguous、venue_ord_id 空、
fin_position 仓行因映射未载 tx 回滚缺席——venue 持仓账外孤儿，对账/
赎回/收益归集断，歧态非终态还持续计 tier2Committed headroom。

## 根因或策略解释

`ExecState` 映射表只载 LIVE/SETTLED/CANCELLED 三个**观测到的**态——
观测集≠全集。OKX DCD order-status 词表全谱七态
（SDK `DcdOrderStatusState`=initial/live/pending_settle/settled/
pending_redeem/redeemed/rejected）：trade 受理后单查即返 INITIAL
（新单建立中=已扣款真成交），旧表未载→空串让位→ambiguous。
名册盲同型：映射表是「见过什么」非「venue 能返什么」——凡 venue
枚举映射，全集权威=官方文档/SDK 词表，对拍补载后才准上线。

## 处置

- `ExecState` 补全七态+CANCELLED/CANCELED 拼写变体：在途三态
  （initial/live/pending_settle/pending_redeem）→open（受理/持仓/
  资本仍锁）、了结两态（settled/redeemed）→closed、拒死两态
  （rejected/cancelled）→failed；未载态仍空串让位禁默认 open
  纪律不变（fail-closed 设计本身无错——错在词表不全）。
- 输入 `ToUpper(TrimSpace)` 归一——SDK 词表小写形/venue 返文大写形
  双 dialect 防同型未载复发。
- 三笔歧单按 venue order-history 实拍纠正：ordId 11856537/11856539/
  11856589→state=open+venue_ord_id 落账+fin_position 仓行补录
  （reason_code/reason_kv 按 OpenAttribution 同构装配）。

## 证据

- check: `go test ./internal/trading/dcdexec/ -run 'TestExecState|TestDcdExecOrderStatusInitial'`
- result: 全谱映射表锚+INITIAL 端到端（exec=open ordId 落账 pos=1）全绿
- ref: O-70670 / exec#1758/1759/1767 / venue ordId=11856537/11856539/11856589

## 反证条件

若 OKX 将 INITIAL 细分为「受理未扣款」与「受理已扣款」两态且前者可
回滚，INITIAL→open 会短暂多记仓位——order-history 终态对拍面仍兜
（live 集合实况为准），但映射语义需按 venue 新词表再裁。

## 适用边界

只覆 order-status 单查端点词表；order-history 端点词表（live/
pending_settle/settled/pending_redeem/redeemed）已由 fundsave/nav
消费面按 EqualFold 实载——两端点词表不同源，普查须分端点做。
其它 venue/产品族枚举映射同法普查（观测集≠全集通用律）。

## 伴生量表（T-0332）

- gauge_name: fin_execution venue_err_msg LIKE '%未载映射表%' 频次
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：执行件映射闸非探测面——复发观测=ambiguous 行
  venue_err_msg 含「未载映射表」计数（台账可查），归既有对账/
  拒率量表面。
