---
id: inflight-budget-consumption-not-reload
title: 在途覆盖预算必须核销制+方向匹配——每拍重载总额=同一证据无限透支（O-53334事故88伪腿16分钟）
kind: pit
date: 2026-12-01
source: 工单#53707（O-53334 在途镜像设计缺陷生产事故重修——预算重载+方向不匹→trading MTM噪声16分钟88伪腿gross$104）
---

# inflight-budget-consumption-not-reload —— 在途覆盖预算=核销制非重载制（O-53334 生产事故重修 O-53707）

## 事故定案（2026-12-01 13:27-13:43Z，16 分钟 88 伪腿 gross $104.42）

O-53334 在途镜像两设计缺陷合流成灾：
①**预算每拍重载**——transitBudget 每扫一圈把 24h 窗内全部 transfer
   留痕 Σamt 当新额度重算，同一笔 earn_redeem 证据被消费无数次；
②**覆盖方向/账户不匹**——任何账户任何符号的孤差只要 |delta|≤预算
   就盖 acct_transfer 腿。okx:trading 的 MTM 噪声（正负交替振荡）
   每拍都被「在途」名义吸收成伪腿——净额近零但 gross 流水爆炸，
   真钱差信号被彻底淹没。

## 重修三钉（工单#53707 钦定）

1. **预算核销化**：额度=窗内证据 Σamt 按 op 方向归侧 **减去** 同窗
   已记在途镜腿 Σ|amount|（fin_cashflow transit=true 同侧）——
   **腿即核销凭据**，append-only 簿记天然 exactly-once：盖过即耗绝，
   续拍余额为零，不靠任何状态机/标记位。
2. **方向+账户匹配**：op 方向表钦定角色——earn_redeem=earn 户负差/
   funding 户正差，earn_deposit 反向；trading 无任何 op 角色=
   MTM 噪声**结构性不入**（方向不配+零预算双保险）；表外 op
   （dcd_settle/dcd_baseline 族）零覆盖 fail-closed。
3. **transit 柱精确取**：transit_stuck/核销消费面按
   source_table='md_account_events' AND transit=true——守恒配对腿
   （transit=false）与 fin_venue_bill 单边账概不入集。

## 推广律

- **证据型预算必须核销制**：凡「凭历史证据额度覆盖当下差异」的
  机制，覆盖行为本身必须在同一本 append-only 账上留下扣减凭据，
  使余额=证据−已用可机读推导。每拍重算总额=同一证据无限透支。
- **覆盖=方向命题不是幅度命题**：「这笔钱在飞」同时断言来源户
  该降、目的户该升——只匹配幅度不匹配方向=把噪声当信号吸收。
- **噪声入盖测试必做方向负锚**：trading MTM 振荡 N 拍零腿是
  在途机制的及格线（TestTransitMtmNoiseTenBeatsZeroLegs 在案）。

## 关联

- 事故矫正：migrations/fin_0303（append-only 反销 net +$0.109959，
  证行 ops_event#53718，事故现场钉=id11782 存在才插入——测试空架零污染）
- 测试坑：inflightActive 30s 守卫——fin_risk_decision transfer 行
  ts 在 30s 内=reconcile 全跳，夹具证行须 ts 老化出窗否则空转假绿
  （条目 mock-must-eval-predicate-not-substring 同族「空转假绿」教训）
