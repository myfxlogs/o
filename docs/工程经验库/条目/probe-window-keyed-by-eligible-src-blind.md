---
schema_version: 2
id: probe-window-keyed-by-eligible-src-blind
kind: pitfall
risk: medium
status: verified
keywords: [探针滑窗, 枚举覆盖缺口, 持仓豁免, mktstruct, tick 环, klines 无史品种, 联合 universe]
scope: [internal/research/mktstruct 市场结构探针, 多腿探针滑窗枚举面, 持仓面品种豁免槽]
mech: [mech#名册盲]
summary: 探针滑窗 map 以「某腿可判定品种集」为键建仓=另一腿覆盖品种静默不采——mktstruct wins map 初版按 klines 史可判集建槽，持仓面品种若无 klines 史（新上/长尾在册仓）则 tick 环永不采样、两腿全盲，持仓豁免设计意图空转。修法=滑窗键域按「全腿需求品种的并集 universe」建槽，单腿数据缺=该腿不判但窗口照采——枚举面缺口要按「每腿输入条件」反查，不按产出条件正推。
first_seen: 2026-12-04
last_verified: 2026-12-04
skills: []
evidence_refs:
  - type: doc
    ref: internal/research/mktstruct/mktstruct_scan.go（wins 槽=universe 并集建；klines 无史品种保豁免槽 tick 环照采）
  - type: doc
    ref: docs/designs/market-structure-probe.md §分层覆盖（持仓面>主流>中层；长尾不扫）
  - type: doc
    ref: internal/research/mktstruct/mktstruct_test.go TestHoldingExempt（无 klines 史持仓品种 tick 腿仍判实证）
---

## 病灶形

`wins[inst]` 滑窗在「拉取某腿历史成功」时才建槽——初版以 klines 可判集为键：
持仓面品种（fin_position state<>'closed'）若无 klines 史（新上品种/长尾在册仓），
不进 map→60s 拍 tick 环跳过→1h/4h 急速腿与量异腿对它永不评估。
后果形=「持仓豁免」名义在案、实际免采——离钱最近的品种恰是最盲的品种。

## 判据

探针滑窗/缓存 map 的键域必须按「全腿需求品种并集」枚举，不得按
「某腿输入条件可满足集」枚举——单腿数据缺=该腿本拍不判，
窗口/槽位照建照采。同类：多源 join 的 universe 枚举面，
以 any-source 并集建槽，以 per-source 条件做判定闸。

## 修法

universe=持仓品种∪覆盖品种（分层层级定键）；wins 槽先按 universe
全量建，klines 腿拉史败=标 klinesBlind 让位不判，tick 环照常入窗。
测试锚=持仓品种零 klines 夹具证 tick 腿仍出事件（TestHoldingExempt）。
