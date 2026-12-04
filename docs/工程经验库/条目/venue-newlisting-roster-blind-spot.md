---
schema_version: 2
id: venue-newlisting-roster-blind-spot
kind: pitfall
risk: high
status: verified
keywords: [名册盲, venue 新品, 代币化股票, XAAPL, xStocks, bStocks, md_klines, census 对拍, O-60810]
scope: [md_klines 采集面 wildcard, internal/venue/onboard census/mint 名册对拍, fin_venue_symbols, ops_event 认知面]
mech: [mech#名册盲]
summary: venue 新品上架四月余采集面 wildcard 实收（md_klines 42 个 X 前缀 inst_id 自 08-06 在库）而认知面零感知——探针/评估 universe=既有名册，名册外新品全盲（采集存在∧语义缺失=盲非暗）；修法=名册对拍 census×registry→新品升件→评估径（O-60810 普查细胞），族判据=mech#名册盲
first_seen: 2026-12-04
last_verified: 2026-12-04
skills: []
evidence_refs:
  - type: server_fact
    source: postgres
    query: SELECT id,note FROM ops_event WHERE id IN (62268,62222)
    observed_at: 2026-12-04T02:30:00Z
  - type: doc
    ref: docs/designs/analog-organ.md §0.4 钦定实案锚（ops_event#62268——业主全权裁定 2026-12-04）
---

## 病灶形

代币化股票 XAAPL 系 2026-07 上 OKX（xStocks 框架，币安 bStocks 12 月扩至
港股）——采集面 wildcard 实收：`md_klines` **42 个 X 前缀 inst_id**
（AAPL-USDT-SWAP/XIAOMI-USDT-SWAP 首棒 2026-08-11；xStocks 现货系
XNVDA/XTSLA/XSPY/XQQQ/XGOOGL/XAUT 等 8-18 起，各 ~105-114 根 1D 棒在库），
而 ops_event 全史**零认知**至 2026-12-04 业主闲聊才发现（求知票 #62222
已立调研面，钦定锚=ops_event#62268）。

## 根因（族机制=mech#名册盲）

感知系统只看它被告知要看的东西——探针 universe=既有名册（持仓面∪主流∪
中层名册），名册外新品**探针在跑也看不见**。采集存在∧语义缺失=盲非暗：
数据在库四月余不等于被感知。同族实证=BTC 12-02 暴跌 −9.7%/25h 零升件
（O-60730 根修=mktstruct 探针，姊妹条目 probe-window-keyed-by-eligible-src-blind）
——两案跨 klines/venue 品类两域同机制复发，孤立修=打地鼠。

## 修法（钦定模式=名册对拍→盲区升件→评估）

- venue 新品普查细胞（O-60810 先行票）：`fin_venue_symbols` 普查表
  census×registry 同构对拍（mint 拍同构先例在案）→名册外新品升件→
  评估/求知径——本案直接解。
- 族断言随 mech#名册盲 册走（analog_card scope=mech#名册盲 在案）：
  第三案（新 venue/新品种类/新数据源）再发=召回同族机制+本修法模式，
  施工票带着判例进场不从零设计。

## 反证条件

- check: 名册对拍 cell 上线后，venue 新上架品种仍零升件零评估。
- falsifies_when: 新品在库 N 天内普查对拍产出升件/评估行——则「名册外
  全盲」判据在该域失效，族断言须回查。

## 适用边界

- 本条目=名册外新品盲（venue listing 域）；已知名册内的感知缺口
  （BTC 暴跌案/mktstruct universe 内盲）走各探针域自身修法——同族
  不同针，类推层只管机制迁移不管传感器本体。
- 「盲非暗」判据通用：凡「采集/写入在跑而下游认知面零事件」组合，
  先查枚举名册完整性再查探针逻辑。
