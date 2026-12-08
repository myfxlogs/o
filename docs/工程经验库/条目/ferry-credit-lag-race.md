---
schema_version: 2
id: ferry-credit-lag-race
kind: pitfall
risk: high
status: verified
keywords: [摆渡, transfer, Insufficient balance, 51736, 落账迟滞, 竞速, dcdexec, funding户, AssetTransfer, 余额确认闸]
scope: [internal/trading/dcdexec, internal/trading/okxexec, cmd/core/earn_tier2.go, OKX funding/trading 户]
mech: [名册盲]
immune_layer: [机制防呆]
summary: venue 内部划转（trading→funding）终态 success≠资金可下单——落账迟滞窗内立即发单必撞 Insufficient balance 歧态；凡「转账成功后下单」序必须插余额确认闸（实余≥订单额才许发，秒级证据重查），禁盲发禁长定时
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: ticket
    ref: O-70620
  - type: doc
    ref: internal/trading/dcdexec/ferrygate.go
  - type: position
    ref: fin_execution 51736 三连（1735/1731/1727 ambiguous）
---

## 事实/症状

DCD 开仓摆渡成交同秒下单仍歧：05:27 ZEC-USDT-270101-700.0-P $450
venue 51736 Insufficient balance→05:32 摆渡成（缺额 450 精确到账
transId=3452342418）同秒 LINK-USDT-261218-6.8-P 仍歧同因；51736
三连同形（1735/1731/1727 全 ambiguous）。每败烧一次摆渡+产品
30min 冷却，候选池空转。

## 根因或策略解释

`/asset/transfer` 终态 success=venue 受理划转，funding 户余额
入账有迟滞窗（亚秒~秒级实测）——「转账 API 成功」与「扣款源
户实余可用」是两个不同真态，旧码把前者当后者用=竞速盲发。
名册盲同型：划转方向/到账户的可用性不在转账回执里，在
`/asset/balances` 实况里。

## 处置

- `dcdexec.ferryBalanceConfirm`：摆渡终态确认后、DcdTrade 前重读
  `FundingAvail`——实余≥订单额（0.01 尘埃容差同 deficit 闸）才许发。
- 未达=秒级有据重查：每拍 FundingAvail=venue 实况读（证据驱动
  停止），缺省 20s 窗/1s 拍（Deps.ConfirmWait/ConfirmEvery 可注，
  桩测短窗）；窗满未达=exec failed 如实败（订单未发=无歧态，
  资金已在 funding 户下拍 Open avail 达标走 deficit≤eps 直通自愈）。
- 读败即退 fail-closed（读面病态证据链断不盲等）；歧态势纪律不动
  （只读不重发不补单）。

## 证据

- check: `go test ./internal/trading/dcdexec/ -run TestFerry`
- result: 四案全绿——迟滞窗内到账放行/窗满未达 failed+DcdTrade
  零调用/确认读败 fail-closed/无摆渡径零额外 venue 读
- ref: O-70620 / internal/trading/dcdexec/ferrygate.go

## 反证条件

若 venue 方言改为「划转回执即含到账后余额」或同步入账（回执
avail 字段实证），确认闸可退化为单发后复读一次；当前 OKX 方言
下 balances 实况为唯一真源。

## 适用边界

只覆「内部户间划转→同 venue 下单」竞速；跨 venue/跨链到账
（链上确认数）另有确认语义不在本闸。非 USDT 锁仓币摆渡域界
原样（直通 venue 仲裁）。

## 伴生量表（T-0332）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：执行件竞速闸非探测面——复发观测=fin_execution
  venue_err_code=51736 频次+摆渡后 failed(余额确认窗满未达)
  计数（台账可查），归既有对账/拒率量表面。
