---
id: inflight-budget-consumption-not-reload
title: 在途覆盖预算必须核销制+方向匹配——每拍重载总额=同一证据无限透支（O-53334事故88伪腿16分钟）
kind: pit
date: 2026-12-01
source: 工单#53707（O-53334 在途镜像设计缺陷生产事故重修+复审#53816打回返修——预算重载+方向不匹+completion核销不闭+矫正随迁移重放四坑定案）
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

1. **预算核销化+链序约束**（返修 r2——打回#53816 对齐）：负侧（源户）
   预算=Σ证据amt−Σ负向完成腿；正侧（目的户）预算=**上游源户负向累计
   消耗**−本户正向累计消耗——钱须先离源户才可言到目的户，trading MTM
   噪声无上游消耗=零预算结构性不盖。消耗=侧户**全** acct_transfer 腿
   按符号分档累计（transit 镜腿+守恒配对非transit镜腿+fin_venue_bill
   账单腿同算——**完成路径中性**，否则守恒配对完成的转账不耗预算=
   证据残留残盖洞，打回③定案）。
2. **方向表须对生产真链取证非臆想**：初版 earn_redeem=earn→funding
   表错——生产实证（risk_decision#35796/腿#11648-11651）赎回穿
   funding 摆渡终户 trading（RedeemToTrading 开仓链，funding 穿行段
   账单腿同刻±自抵）；方向表 earn_redeem=earn负/trading正、
   earn_deposit=trading负/earn正。
3. **transit 柱精确取**：transit_stuck 只算 source_table=
   'md_account_events' AND transit=true——守恒配对腿/fin_venue_bill
   单边账概不入集。
4. **事故数据矫正不随 schema 迁移重放**（打回①定案）：初版 fin_0303
   载反销 insert——矫正若已他径落账（#11783锚53719），部署即二次
   翻账；数据矫正=一次性事实动作归 ops_event 锚证径，schema 迁移
   纯 DDL 零数据 insert。
5. **新机制预算/消耗账须部署激活时点建基线**（打回#53946 r3 定案）：
   凡「历史窗内 legs 累计」充预算消耗面，部署前旧机制/噪声腿会污染
   账基——生产实读 trading 史噪 ±~3700腿/24h：不建基线则正侧预算
   被史腿压负（真赎回饿盖）∨史噪虚充上游消耗（噪声吸收病换向复活）。
   基线源=schema_migrations applied_at（append-only 簿记天然件零新增
   状态）；证据+消耗双查询同闸 ts>=activation。正侧预算另加证据帽
   （≤min(上游核销,证据额)——异链同户腿消耗不虚充）。迁移期测试
   必备形=预置激活前史噪数千腿后真链既不饿盖也不错盖。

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
