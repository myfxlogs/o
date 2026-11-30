---
schema_version: 2
id: retained-anchor-falsifies-clean-gate
kind: pitfall
risk: medium
status: verified
keywords: [蓄留锚, dedup锚, 未决升件, 生成面, 能力面扫描, 门词, 前提恒假, 结构性饿死, O-49037, runbook]
scope: [scripts/cognition, ops_esc_pending读面, 生成径]
summary: 「净态=0」类门词遇蓄留 dedup 锚恒假→下游生成径结构性
  饿死；修法=门词显式开锚判约定（处置行载保留声明词，会话判锚
  零 schema），锚=抑铃桩不耗注意力不该计入「未决」。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49037
  - type: doc
    ref: scripts/cognition/runbook.md
  - type: server_fact
    source: postgres
    query: "SELECT * FROM ops_event WHERE event='能力面扫描' 近7d计数=0"
    observed_at: 2026-11-30T08:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

①½ 生成面门词「未决升件=0」意在「信号面净=注意力余裕才探未知」，
但蓄留 dedup 锚（#48334 类——处置行声明保留、专为折叠同簇续火
的抑铃桩）恒使未决计数≥1 → 前提恒假 → 能力面扫描 7d 零行实证
结构性饿死（工单#49037，源=自问#48963）。

## 根因

门词把「未决升件计数」当「注意力占用」代理，但**蓄留锚不占注意力**
——它恰是为「不再被打扰」而存在的件。计数面（ops_esc_pending 行数）
与语义面（是否有真未决需处置）在锚件存在时系统性背离；前提词
未声明锚判例外=机制性死锁。

## 修法

取票面候选①（会话判锚零 schema）：门词改「未决=0 ∨ 未决件皆为
蓄留锚」+锚判约定——会话读该升件最新处置行，载「蓄留锚/锚存/
锚保留」类保留声明词即计锚。次选②锚件机器标行行臂判被否（重）。

## 判例

「计数=0」前提词设计时须先问：**有没有合法的非零常驻态？**
保留态/抑制态/长稳态件会让裸计数前提恒假——凡「=0 才触发」的
门，配套必须有「非零但等价净」的判词出口，否则该面结构性饿死
且无告警（零行本身不报错）。
