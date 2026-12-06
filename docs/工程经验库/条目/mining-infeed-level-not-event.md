---
schema_version: 2
id: mining-infeed-level-not-event
kind: pitfall
risk: high
status: verified
keywords: [挖矿入账, mined_inventory, mining_infeed, hedge, 对冲, 感知链, level, event, 量表, ops_event, O-70240, 入账零响应]
scope: [cmd/core/hedge_inv.go, cmd/core/hedge.go, cmd/core/hedge_tail.go, internal/trading/binanceexec, ops_event mined_inventory/mining_infeed]
summary: 库存推导行是 level 不是 event——入账到达不产生任何事件行，处置环/账页对「入账」零可见；根修=环比上行≥eps 时独立 ticket=mining_infeed 事件行落账，对冲面检查仍归 hedge 拍尾
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: doc
    ref: cmd/core/hedge_inv.go
  - type: doc
    ref: cmd/core/hedge_inv_test.go
  - type: doc
    ref: docs/decisions/D-70010-矿存对冲口径裁定.md
---

## 事实/症状

2026-12-06 业主负反馈 ops_event#75757「今日挖矿入账 O 零响应」
并手动平 OKX BTC-USD-SWAP 空单（#75753）致矿存裸敞口。实账复盘：
感知①在案——deriveInventory venue 实读（现货+活期−应付）12-06
04:02 检出现货 +0.007141 BTC、库存 0.057472→0.059852 并落
mined_inventory 行；响应③半在——同拍 hedge_exec sell 0.0024BTC
机械补对冲、12:39 业主手平后 19s hedge_exec sell 0.0598BTC 又
自动回补空单。**断点=②认知**：入账全程无任何「事件」行——
mined_inventory 是库存水平量（level），处置环/账页/唤知会话对
「入账到达」这一事实零可见，机器静默调仓=零响应观感。

## 根因或策略解释

五环「感→认→行→验→记」中感知环产出的是**状态量**而非**事件**：

- deriveInventory 每拍算 inv=现货+活期−应付，writeDue 判据
  （|Δ|≥eps∨12h 心跳）落的是「当前库存是多少」——入账、DCI 结算
  回款、手工划转在账上同形（都是 level 上行），事件语义被抹平。
- 下游 hedgeOnce 只消费 level（目标-现仓差驱动调仓）——机械响应
  成立但**无叙事**：hedge_exec 行载成交不载因（哪笔入账触发），
  业主/会话无法把「入账→对冲」链读出来。
- hedgeBeatTail 的 hedge_gap 只在「裸敞口∧未调整」时落量表——
  机械成功路径完全静默，无提示面。

教训=**level≠event**：凡「某物水位变化本身即业务事件」的域
（入账/出金/穿越阈值/状态翻转），感知层必须同时落事件行，否则
认知环无米下锅——机器可以对而人看不见，等同于没做。

## 处置

O-70240 根修（只动感知/账面器官件，hedge 业务逻辑零改）：

- `deriveInventory`：库存行写出判据满足后，若 `found && inv-last
  ≥ hedgeInvEpsBTC`（环比上行=入账事件，首行基线/下行/心跳同值
  均不触发）先落 `ticket='mining_infeed'` 量表行——note 载
  旧值→新值→差量+「对冲面检查归 hedge 拍尾」指引；写序=infeed
  先于量行（infeed 败=err 上抛下拍双行重试零丢失；量行败=infeed
  重影一次=有界重影非静默漏）。
- 响应面零新增逻辑：hedge_gap（裸敞口∧未调整节流量表）+
  hedge_exec（成交行）+mining_infeed（事件行）三行同拍邻位=处置
  环可读全链；无对冲场景 hedge_gap 在案照旧。

## 证据

- check: `go test ./cmd/core -run 'TestDeriveInventory|TestHedge|TestTrxHedge' -count=1`
- result: 全绿——TestDeriveInventoryInfeed 三态实证（首行基线零
  infeed/下行零 infeed/上行+0.005 落行且 note 载 0.005000→
  0.010000 +0.005000）；TestDeriveInventoryAnchor 增补断言上行
  落 mining_infeed=1 行。
- ref: cmd/core/hedge_inv.go 入账感知段注释+ops_event#75753/#75755/
  #75757/#74257 真账链。

## 反证条件

- check: 挖矿入账到达（venue 现货/活期实涨≥eps）后 24h 内
  ops_event 无 mining_infeed 行且 mined_inventory 行显示上行
- falsifies_when: 出现该组合=感知行漏写实证（写序/条件判据需重审）

## 适用边界

- 只覆盖 deriveInventory 可读 venue（binance 现货+活期−应付）——
  入账落在未覆盖 venue/账户=仍盲（本票不扩 venue 面，属另票域）。
- 「入账」判据=库存水位环比上行≥0.0001BTC——DCI 结算回款/手工
  划入同样触发（同为资金流入事件，语义正确不误报）。
- 振荡市（入→出→入）每次上行都落行——挖矿入账频次天然低频，
  高频抖动场景需另议节流。
- hedge 环 okcli=nil 整环让位期（凭据缺席）deriveInventory 不跑=
  感知随响应同盲——凭据域非本票面。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：事件感知账行件非阈值告警面——运行实证=ops_event
  ticket='mining_infeed' 行存在性自查（SELECT count(*) …
  WHERE ticket='mining_infeed' AND ts>now()-interval '7 days'）；
  gauges.tsv 无「事件行缺席」谱系对应表。
