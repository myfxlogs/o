---
schema_version: 2
id: equity-quantity-nav-transit-blind
kind: pitfall
risk: critical
status: canon
keywords: [NAV, 币量本位, dd硬线, 权益瞬盲, 摆渡在途, 假回撤, kill_switch, USD折算]
scope: [guard dd 判据链, venue 权益读面, 划转在途, NAV 消费方]
summary: 权益三分量非原子现读——tier2 摆渡在途 $450 三分量同缺=单柱假回撤 dd=5.27%≥3% 处决 5 仓+kill_switch 锁死 35min；币量本位业主令=判决面按币数量不折 USD（价噪结构性出局），在途划转挂账回加归零瞬盲
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: incident
    ref: 2026-12-08 07:25 equity bar 10798.89（邻柱 11250/11249.98）——单柱 $450 瞬盲=tier2 ferry 在途额，dd 硬线误触全平 5 仓+锁死 35min（funding 结算前）
---

## 病灶（双料）

**①权益瞬盲**：okxEq=交易户+funding+earn 三分量顺序现读非原子——
AssetTransfer 受理→对端落账间在途额三分量同缺。ddline 设计注释
早预言「划转瞬间低 11%~81%」，但柱中位数+稀柱门槛（ddBarMinSamples）
只抗半柱内少数派——在途窗长于半柱（摆渡+到账迟滞链可达分钟级）即
整柱穿透。实证：单柱 -$450 → dd=5.27%≥3% → kill_switch+全平 5 仓。

**②USD 折算污染判决**：BTC 持仓市价 ±5% → USD 权益同幅波动 → dd
判据把价格噪声当回撤（收租/对冲簿 BTC 敞口大时 3% 线随时误触）。

## 处置（O-70660——复审驳回#83781 业主裁决重写，Q1=B 成本本位 proxy-dd）

- **权益向量**：`okxQtyNAV`（cmd/core/venue_qty.go）={ccy:qty} 全币种
  数量映射——驳回裁决：只计稳定币=假币量本位（BTC/OKB 数量必入向量）。
  三分量=交易户 tradingFundMap 原生币量（cashBal+stgyEq）+
  fundSaveBalances usd=false 原币量+fin_transit_hold 在途按 ccy 回加。
- **dd 判据=成本本位 proxy**（`okxQtyProxy`/`qtyProxyOf`）：
  proxy=Σ稳定币量+Σ非稳定币 min(venueQty,腿账covered)×avgCost——
  USDT→BTC 换仓 stable−X 与 BTC_cost+X 同额对冲 proxy 不动=无假回撤；
  低卖=proxy 降=真损经成本结转捕获；持仓市价波动不动数量不动成本=
  价噪结构性免疫（BTC±5% dd 不动）。成本引擎 `spotCostBasis`=
  fin_order_leg venue='okx' filled 现货腿（两段式 BASE-QUOTE）均价法
  回放——qty_base=venue 实填唯一真源，sz_unit 未消歧/缺 px 腿禁猜跳腿
  （fin_0047 消费面 fail-closed 同律；成本欠记=proxy 偏低=dd 偏高=
  fail-safe 向）；零成本币贡献 0（业主裁 Q3）；腿账外 venue 数量不计
  成本（covered 封顶）。持仓成本表落库与否=回放单源零双写漂移取径
  （§7.2「新表或快照 DDL 待设计」裁量面——回放即正本无需快照）。
  判据柱序列 src='guard_dd_qty' ccy='USDT'（proxy 单位=稳定币面值）。
- **在途挂账**：`fin_transit_hold`（fin_0371）语义不变沿用——
  until>now() 未到期额按 ccy 回加进向量，proxy 与各币数量同步回加。
- **五分母迁稳定币量**（业主裁 Q2 全确认）：riskGate okx 支=
  `okxStableQtyNAV`（向量稳定币种和——USDT 保证金本位）；
  dirline/shapegate/riskcap/annualJudgment/riskcap_book(rcpNAV)=
  md_equity_curve ledger|report_daily 按币簿记行稳定币种和
  （ccy∈USDT/USDC/USD，48h 鲜窗——nav_gate.go:40 钦定「USD 聚合
  读面续供——按币簿记行另载」同源）。ccy='NAV' USD 聚合退居展示面
  （books_beat/ops_face/selfstate 等对账展示消费不动）；mt5 CFD 支=
  venue 原生 USD 权益不动（域外）。
- **配套索引**：fin_0373 fin_order_leg_costbasis_idx——(ts,id) 部分
  索引 WHERE venue='okx' AND state='filled'，谓词全字面量 IMMUTABLE，
  供每拍回放有界。

## 判据

- 摆渡在途窗采样→零 >1% 假柱（挂账回加后 proxy 连续）；
- BTC±5% 价动→dd 测量不变（判据输入无价字段，结构性免疫）；
- 换仓 USDT→BTC→proxy 不动（qtyProxyOf 对冲锚）；低卖→proxy 降=真损。

## 教训

「非原子多分量读+异步划转」组合=任何求和型指标的固有盲窗——中位数
聚合只能抗少数派污染，抗不了整窗级缺额。根修方向二选一：分量快照
原子化（跨 RPC 不可原子→不可行）或在途额显式回加（本案取径）。
判决面与展示面口径分离：USD 折算可留展示，禁入判决——价资产波动
是市场噪声不是组合损失。
