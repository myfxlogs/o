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

## 处置（O-70660）

- **币量本位 NAV**：`okxStableQtyNAV`（cmd/core/venue_qty.go）=稳定
  币（USDT/USDC/USD）数量合计——交易户 tradingFundMap 原生币量
  （cashBal+stgyEq）+fundSaveBalances usd=false 原币量+在途挂账回加。
  dd 硬线 AttachEquity 与 riskGate okx 支共享同闭包（#9802④ 纪律沿用），
  判据柱序列 src='guard_dd_qty'（旧 guard_dd_bar=USD 折算退役判读面，
  历史行保留）。BTC±5% 价噪对 dd 结构性零影响（币量不变）。
- **在途挂账**：`fin_transit_hold`（fin_0371）——写入方（dcdexec
  摆渡/earn mover）划转受理后 INSERT(ccy,amt,until=now()+120s)，
  TTL 自过期不落 delete；读面 `until>now()` 未到期额回加=在途钱仍
  属己。漏挂/漏删=漏判向非误杀向。
- **消费方对账**（venue_qty.go 头注全谱）：dd 硬线+riskGate okx 支
  =本票迁移；md_equity_curve ccy='NAV' USD 聚合=nav_gate.go:40 钦定
  「USD 聚合读面续供——按币簿记行另载」（业主令 2026-11-09 按币
  数量行本已供判据原料），annualized/shapegate/riskcap/ops 面标量
  判据消费方逐件迁移列后续；mt5 CFD 支=venue 原生 USD 权益不动。

## 判据

- 摆渡在途窗采样→零 >1% 假柱（挂账回加后稳定币量连续）；
- BTC±5% 价动→dd 测量不变（判据输入无价字段，结构性免疫）。

## 教训

「非原子多分量读+异步划转」组合=任何求和型指标的固有盲窗——中位数
聚合只能抗少数派污染，抗不了整窗级缺额。根修方向二选一：分量快照
原子化（跨 RPC 不可原子→不可行）或在途额显式回加（本案取径）。
判决面与展示面口径分离：USD 折算可留展示，禁入判决——价资产波动
是市场噪声不是组合损失。
