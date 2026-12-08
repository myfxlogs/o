---
schema_version: 2
id: passthrough-param-decouple-from-upstream-shrink
kind: pitfall
risk: high
status: verified
keywords: [riskcap, f_active, NotionalSz, 缩水, 帽越单, 透传, dcdexec, 显式参数, 解耦]
scope: [internal/trading/dcdexec, internal/portfolio/riskcap, venue 下单名义额径, earn tier2 BTC-C 臂]
mech: [口径随消费]
immune_layer: [canon, 机制防呆]
summary: 上游截量（riskcap rc.Eff<Want）与下游透传参数（spec.NotionalSz）解耦=帽越单——显式 sz 在候选期按 Want 预折，帽缩水后仍透传旧值，venue 实单>批准/泊账额。通用律：凡「先算参数→后过截量闸→再消费参数」链，截量后参数必须按 Eff/Want 比例重算或缩水即拒，禁透传截量前值；重算截零=fail-closed。
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: commit
    ref: O-70630E（fix/70630e-capdecouple）
  - type: doc
    ref: internal/trading/dcdexec/ccy.go:42（resolveNotionalSz 缩水重算件）
  - type: doc
    ref: ops_event#85213 复审残欠（启用前置判词）
---

## 坑

O-70630 BTC 臂 `spec.NotionalSz` 在候选期按 `NotionalUSD/spot` 预折
（wantUSD 锚）。`dcdexec.Open` 内 riskcap.Eval 可缩 `NotionalUSD`
（f_active 配键激活后 rc.Eff<Want），但 `resolveNotionalSz` 遇
显式 sz 直接透传——venue quote/trade 实收**缩水前** BTC 额，
fin_execution/泊账记**缩水后** USD 额：帽越单+双侧账实差。

当时双不可达（f_active 键缺=no_f_active 恒 Eff=Want +
tier2_btc_enabled=false）故潜伏；f_active 配键或开闸任一激活即
引爆——复审#85213 列为启用前置残欠。

## 判读

- 链序陷阱：「参数先行→闸后置→参数直通」三段式里，闸的输出
  （Eff）与参数的输入（Want）错位——任何在闸后仍用 Want 口径的
  派生值都是同型病灶。
- 修向取舍：比例重算（本案）保持「帽=节流」语义与空 sz 径一致；
  「缩水即拒」会把帽变 kill-switch 改变族语义——按调用方原语义选。
- 截断方向永远向保守侧（8dp trunc 向下=少部署不多部署）。

## 处置

`resolveNotionalSz` 加 wantUSD 参：显式 sz 且 `NotionalUSD<wantUSD`
→`sz×Eff/Want` 截 8dp 重算，截零 fail-closed；未缩水直通零漂移。
桩锚：端到端帽激活实证（quote 收 0.00625 非 0.05）+纯函数三态。
