---
schema_version: 2
id: lesson-miner-business-signal-noise
kind: pitfall
risk: high
status: verified
keywords: [fin_eng_lesson, 教训矿工, market_structure, desk_lifespan, hunger_gap, 研究交付, 输入分类, 扫雪treadmill]
scope: [hunger, miner, inferloop, lesson_pipeline]
summary: 教训矿工把全部 event=升件 当工程病灶候选——业务感知/卫生/动机信号被误矿并诱发 learn_canon 二级扫雪；矿输入必须先做领域分类，业务信号只在同 scope 伴随处置败/闸坏证据时进矿
first_seen: 2026-12-07
last_seen: 2026-12-08
evidence_refs:
  - type: ticket
    ref: O-79060
  - type: doc
    ref: internal/portfolio/hunger/miner_taxonomy.go
  - type: doc
    ref: internal/portfolio/hunger/miner_taxonomy_test.go
---

## 事实/症状

`miner.go` 旧高危面把全部 `event='升件'` 一律当工程教训候选：
2026-12-05/06 的 `market_structure(_pos)` 市场事实帧、`desk_lifespan`
票桌卫生终局、`动机/hunger_gap` 目标发起输入、研究员 digest 交付全被
落进 `fin_eng_lesson` pending（#157-166）；`inferloop` 又对复火签名再升
`learn_canon`，形成第二级扫雪（证 #68047/#68163）。

## 根因或策略解释

升件是统一信号总线，不天然等于「工程病灶」。市场结构、票桌寿命、动机
缺口、研究交付都是**行动输入或业务产出**——它们该被唤知/风控/目标票径
消费，不是工程免疫系统要归纳的故障模式。矿工只按事件类型和签名聚类、
不看信号领域，必然把高音量业务噪声当作高信号教训。

## 处置

- 矿工聚类前先过输入分类面（`miner_taxonomy.go`）：黑名册
  `market_structure`/`market_structure_pos`/`desk_lifespan`/`动机`/`finding` 与
  研究员交付升件默认剔除；
- 豁免唯一径：同 `esc_class+esc_scope` 在扫窗内伴随 `处置败/处置失败/闸坏`
  证据——此时命题已从业务事实转为机制失效，保留进矿；
- **自叙事≠伴随证据**（复审#80767 补钉）：候选行自身 note 命中「闸坏」
  不构成豁免——黑名册升件=候选永非证据（自身与 sibling 同族行皆然），
  证据只取处置/判词/工程类升件等候选外行；否则黑名册行只要在题面写
  「闸坏」即可零独立证据自豁免进矿，分类面形同虚设；
- 断流/对账/部署/审计等工程类默认放行，不做宽 whitelist 首版——避免
  分类根修把未登记工程病灶面一并灭掉；
- 只修矿工输入侧，不用「inferloop 不再升 learn_canon」单灭二级放大——
  假候选不进矿，二级扫雪从源头断。

## 证据

- check: 基线 `miner.go` 回放 2026-12-05/06 夹具红：`n=5 pending=5`；
  分类根修后同夹具 `n=0 pending=0`
- check: `TestMinerEngineeringEscClassesStillMine`——断流/对账/部署/审计
  四类单件升件仍各产 pending
- check: `TestMinerNoiseScopeFailureEvidenceExempt`——同 scope 机制失效
  证据存在时黑名册簇恢复进矿
- check: `TestMinerNoiseSelfNoteFailureWordsNotExempt`——候选原题自含
  「闸坏」零独立证据时 n=0 不进矿
- check: `TestMinerNoiseSiblingEscNotEvidence`——sibling 同族升件互证
  不构成豁免，两行同 scope 全灭
- ref: fin_eng_lesson#157-166 已判弃；验收锚=工单#79060

## 反证条件

- check: 若某黑名册类后续被证明主要承载机制失效而非业务事实，应收窄到
  scope 级或移出黑名册；
- falsifies_when: 出现断流/对账/部署/审计类升件被分类面误杀的生产反例。
