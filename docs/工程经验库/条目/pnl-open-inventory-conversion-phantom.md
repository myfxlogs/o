---
schema_version: 2
id: pnl-open-inventory-conversion-phantom
title: 净产幻影·持仓期资产转换腿——开仓买入被当即时亏损
kind: pitfall
risk: high
status: verified
keywords: [fin_pnl_net, fin_pnl_bucket, spot_buy, open_inventory, closed_at, 资产转换, 幻影亏损, funding-hedge]
scope: [internal/ledger, migrations/fin, cmd/core 判据面, OKX funding-hedge]
source: 工单O-87089（fin_cashflow#316/#317 仓 2026-12-08 15:28 开仓 spot_buy -49.8279 USDT 入账即损，profit_daily 24h -5.8→-55.69、30d +31.32→-18.58；venue 实持 SATS/OKB≈$49.79）
---

## 事实/症状

现货买入腿（spot_buy，USDT 域）带 `position_ref` 在册时，
fin_pnl_net 按 `occurred_at` 即时计入策略桶——开仓瞬间 USDT
流出被记为已实现亏损，而对应资产腿（SATS/OKB 等 native ccy）
被 `ccy IN ('USDT','USD')` 域闸滤掉：**资产转换两腿只计一腿，
方向还是亏的那腿**。funding-hedge #316/#317 实证：开仓两腿
-49.8279 合计，venue 同刻实持约 $49.79 币本位资产——NAV 未动，
判据面 profit_daily 却跳 -49.8。

## 根因或策略解释

fin_0236/fin_0300 判别式只豁 `position_ref IS NULL` 的账外腿；
在册仓腿无「持仓期非实现」语义——`position_ref NOT NULL →
strategy` 无条件入桶。Go 侧 realizedSQL（caliber.go）本就按
`p.closed_at` 归窗实现日=平仓日，**PG 视图面缺同口径=两实现
径漂移**：同一笔实现损益，报告口径按平仓日、判据口径按腿日，
持仓期腿在判据面提前显形为「亏损」。

## 处置

fin_0381（O-87089）视图/算式根修，历史 cashflow 零改写：

- spot_buy/spot_sell 腿解到仓位（`eff_pos=COALESCE(position_ref,
  pair)`——直挂∨fin_0236 配对豁免腿）→ 仓 `closed_at IS NULL`
  归 `open_inventory` 桶：持仓期置换流量=非实现损益，显名出
  判据面（fin_pnl_net=strategy 桶自动排除），账房全桶仍见；
- 仓已平 → `occurred_at` 重写为 `closed_at`：实现时点=平仓日，
  与 Go realizedSQL「腿差按 closed_at 归属」逐语义对齐；
- 配对腿归桶顺走 eff_pos 仓链——simdrill 模板仓配对腿由平桶
  strategy 归 drill（顺带根修存量漏口，对齐 Go p2.strategy 拒收）；
- 性能：配对解析收敛 SELECT 标量子查询+CASE 守卫，仅 spot
  NULL-ref 行付 ±120s 窗扫（occurred_at 无索引，全行 LATERAL
  =O(n²) 禁形）。

边界如实声明：bare_bag_usd 是 fin_position 列非 cashflow 行，
视图面不合成袋腿——「平仓带残袋仓」视图净产少计 bag 估值
（保守方向非虚增，袋阈 $1 罕见面），袋冲回归 Go realizedSQL
第四并集腿独有。

## 证据

- check: prod TEMP VIEW 重放（o-postgres psql 单会话）
- result: #316/#317 spot_buy 腿→open_inventory；new_24h=-5.8947
  vs old_24h=-55.7227（幻影 -49.8279 移除）；new_30d=+31.1414
  vs old_30d=-18.6865；bucket_dist 30d open_inventory=2/-49.83；
  行集 diff 仅 spot 腿（fee/funding 零漂移，count 1302=1302）
- ref: commit fin_0381；回归 TestPnlOpenInventoryCaliber 四案
  （持仓/全平/部分平/残尘）+ TestFinPnlNetCaliber/TestRealizedCaliber 不破

## 反证条件

- check: 若后续发现「持仓期 spot 腿确有应即时计损场景」（如
  强平/穿仓即时实现），open_inventory 一刀切会漏计——现货腿
  无强平语义，出现此类 venue 行为即推翻
- falsifies_when: venue 对现货腿产生 closed_at 之外的实现事件
  （如利息/强平罚没挂 spot kind）

## 适用边界

- 仅 USDT/USD ccy 域腿（native 币本位腿本就域外）；
sim venue 行天然滤；simdrill 模板仓走 drill 桶同拒。
- 配对腿多仓同窗 ±120s 同币种反向极端形态取 LIMIT 1——
  归属仓取任一命中（原 EXISTS 判别同粒度，未收紧）。
- 视图面与 Go realizedSQL 仍差 bare_bag 腿（见处置边界声明）。
