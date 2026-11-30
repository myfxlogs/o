---
schema_version: 3
id: mining-inv-hedge-dci-split
kind: case
risk: medium
status: active
keywords: [hedge, dci, 挖矿库存, 双押, 对冲基数, 覆盖call, 拆仓]
summary: 同一笔挖矿BTC上全量叠「OKX空腿+币安DCI卖出call」=双押净偏空——涨过行权价币被接走而空腿续亏实亏。裁定:拆开,DCI在持本金剔除对冲基数。
first_seen: 2026-11-30
last_verified: 2026-11-30
evidence_refs:
  - {type: commit, id: "f991824fd(deriveInventory DCI剔除)"}
  - {type: ops_event, id: "量表 strategy_decision(inventory_policy)"}
  - {type: ops_event, id: "hedge_exec hdge1796038096135825628 filled 5.74张@59691.7"}
---

# 挖矿库存：对冲空腿与 DCI 卖出 call 拆开，禁同币双押

**情境**：挖矿 BTC 躺币安现货/活期；O-41030 对冲罩按库存量在
OKX 开等额空腿锁美元价；O-50205 DCI 执行件又把可用 BTC 申购
DCI BTC-C（持币卖 covered call 吃权利金）。两链同咬 `mined_
inventory`/可用额——原口径把 DCI 在持本金计入对冲基数，
同一笔币上叠满两层=delta≈-1.3 净偏空。
**实数**：0.0574BTC@$59.7k≈$3.4k 名义；涨过行权价情形=币按
行权价被接走+空腿继续亏=锁定后仍实亏（锁定=应涨跌免疫）。
**根因**：库存推导把「已被期权结构占用的币」当作自由币再配
对冲——敞口簿记没区分自由敞口与已封顶敞口。
**判据挂接**：`deriveInventory` 只计现货+活期−应付；DCI 在持
（PENDING/PURCHASE_SUCCESS/SETTLING）不入基数——DCI 申购成交
→对冲基数自缩→hedge 环 ReduceOnly 买回；结算回款落现货→
自动回计。锚=cmd/core TestDeriveInventoryDCIFilter（在持档断言
期望=现货项零加）。
**回改点**：semantic:deriveInventory 对冲基数口径——日后改库存
语义（如其他venue/币）须复核「该仓位是否已带方向性结构」再入基数。
**观察面**：DCI 实收权利金 vs 空腿资金费净额（fin_venue_bill 管道
守恒+hedge_cost 日摊行）——2-4 周真数后调 exec_notional_pct/
hedge.ratio 两热键决定倾斜；极端单边市可临时 ratio→0 纯DCI。
**适配界**：仅限 BTC 挖矿库存域；其他 venue/币开仓入库存前
先核是否自带封顶/保底结构。
