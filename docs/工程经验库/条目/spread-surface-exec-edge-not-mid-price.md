---
schema_version: 2
id: spread-surface-exec-edge-not-mid-price
kind: pitfall
risk: medium
status: verified
keywords: [价差面, 跨所, mid price, 可执行边, bid ask, 费后阈, O-49732, oppsurface]
scope: [research 臂, 机会面, 行情消费]
summary: 跨所价差机会面禁用中间价差（mid−mid）当收益——mid 差存在
  ≠ 可吃：两 venue 盘口互含时价差不可执行。机会行必须用可执行边
  max(0, b.bid−a.ask, a.bid−b.ask)/mid + 双边 taker 费后阈；
  mid-only 信号会系统性高估机会面（虚报菜单=下游误裁）。
date: 2026-11-30
source: 工单O-49732（oppsurface 面④设计定案——execEdge 纯函数+
  费后阈锚测钉死「盘口不可吃=零行」）
---

## 坑型

`md_ticks` 有 bid/ask/last 三价。算跨所「价差」最省事的写法是
`|last_a − last_b| / mid`——但这是**中间价差**：

- 两 venue 盘口互含（a.bid < b.ask 且 b.bid < a.ask）时 mid 有差、
  **无任一方向可执行**——价差是报价噪声非机会；
- 即便单向可吃，可吃边=对手方 bid/ask 实价，比 mid 差再扣自身
  spread——mid 口径系统性高估。

机会面（喂裁定/提案的菜单）用 mid 差=虚报：下游按 net_apr 排序会把
不可执行的「机会」排到真机会前面。

## 判据

跨所/跨面价差折算三件套缺一不可：
1. **可执行边**：`max(0, 对手bid − 本方ask)` 双方向取正（买低卖高
   真实盘口，非 mid−mid）；
2. **双边成本**：taker×2（两腿皆市价单）入 cost_apr；
3. **费后阈**：net≤0 不产行——mid 有差但盘口吃不到=非机会，
   诚实缺席优于噪声入菜单。

年化口径（若折 APR）须在 risk_label 显式载 horizon 假设——价差边
非真 APR，假设窗=菜单口径非预测。
