---
schema_version: 2
id: mt5-profit-stream-healthy-triple-cover
kind: pattern
risk: medium
status: verified
keywords: [mt5, OnOrderProfit, OnOrderUpdate, OrderHistory, 平仓盈亏, realized, trade_pnl, 会话活性, 半开连接, deadstream, mt5deal]
scope: [internal/mt5, internal/mt5/collector.go, internal/mt5/session.go, internal/mt5/orderupd.go, internal/mt5/balanceops.go, internal/mt5/realizedbook.go]
mech: [推流断流, 会话管理, 簿记幂等]
immune_layer: [机制防呆]
summary: MT5 平仓 realized 入账=三径冗余（OnOrderUpdate 当拍流+OrderHistory 15min 轮询+recon_adjust 兜底）同幂等键 deal TicketNumber——「OnOrderProfit 不入账」是语义误读非缺陷（该流=账户摘要非平仓事件）；残留真缺口=conn 半开检出只靠报价帧龄看门狗（300s+周末静默即误判收尸），补 unary 活性探针连败判死
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: [mt5-orders-streams]
evidence_refs:
  - type: ticket
    ref: O-70740
  - type: doc
    ref: internal/mt5/sessionprobe.go
  - type: server_fact
    ref: SG o-core 生产取证 2026-12-08（venue=xmglobal OrderHistory 实读 2 平仓行 vs fin_cashflow 对拍）
---

## 事实/症状

业主立案「OnOrderProfit 推送流（平仓盈亏事件）长期缺陷：已实现
盈亏可能不入台账/延迟入」。三通道取证定谳：**链路健康，立案
语义有误读**——

- **OnOrderProfit≠平仓盈亏事件**：该流推 `ProfitUpdate{Balance,
  Equity,Margin,FreeMargin,Profit,MarginLevel,Orders[]}` 账户摘要
  （~1Hz 持仓态/空仓静默 push-on-change），消费=md_account_events
  'order_profit' 权益事件行。平仓 realized 实走 **OnOrderUpdate
  deal 帧（当拍）+OrderHistory 15min 轮询（兜底）**，同幂等键
  deal TicketNumber 先至者落账（O-56150 已部署）。
- **生产对拍**（2026-12-08，o-core 镜像 44d21c98516a 含 O-56150）：
  venue OrderHistory 14d 窗 2 笔 GOLD# 平仓（comment=
  o54600-swapaudit）——deal 1731497461(-0.86)→fin_cashflow
  id=12388 mt5_deal 入账 lag=4m22s（O-56150 部署前=轮询径时代，
  拍距内正常）；deal 1731297399(+39.44)→recon_adjust id=12146
  先簿，canonical mt5_deal 路径经「人工先例容差闸」正确跳过不双
  记——**两笔 realized 全部入账，无丢失**。
- **会话面健康**：容器 13:39 重启后 xmglobal 会话起→227 符订阅→
  order_profit 订阅回执（0 仓）→OnOrderUpdate 开流无 Unimplemented
  WARN（网关实现在案）→md_ticks 推流正常。

## 根因/机理

真缺口（取证后残留，非立案预判）：conn 级半开（对端不发 FIN）
时所有流 Recv 永阻不返 err——唯一检出=OnQuote 死流看门狗按
「末实报价帧龄>mt5.tick_dead_sec(300s)」判死。两边界：①检出延迟
=死流阈量级；②周末/薄市报价合法静默期看门狗照判死=每 300s 无谓
重连收尸（行为在案不改）。事件流（OnOrderProfit/OnOrderUpdate）
帧龄判据结构性不可用——空仓/无事件=合法零帧，「无帧」不能证流死。

## 处置/修法（O-70740 落地）

`sessionprobe.go` 会话活性探针：周期 unary `AccountSummary`
（CallCtx 90s 预算内必返成败，与持仓态解耦空仓期照跑）——连续
`sessProbeFailsFail=2` 拍败→profitErr 送「会话活性探针连败」真因
+cancel 收尸走 session() 正常死法→外层退避重连（复挂序
sessTok+CheckAlive 不动）。拍距 `mt5.sess_probe_every` 缺省 60s
热启（owner 域已登记 dmwrite+config-write-domain）。入账对账钩=
`bookRealizedDeal` 成功日志加 `lag=`（occurred→book 秒差——
<1min 验收判据从此日志面可直读）。

## 验收锚

- 桩测三案：连败判死（profitErr 真因+cancel 双发）/交替瞬断不炸
  （fails 归零）/ctx 死自退零调用。
- 产线待验（部署后）：真平仓 lag<60s 日志实证；杀会话自愈=重连+
  OrderHistory 2h 重叠水位补账不丢。

## 教训

- 「推送流 X 不入账」立案先对消费链归属——本案 X=权益摘要流，
  realized 归 Y=事件流+轮询；按消费方实码定性非按流名猜。
- 事件型推流（push-on-change/事件触发）的活性判据≠帧龄——合法
  静默与流死同貌，conn 级活性须 unary 探针与内容流解耦。
