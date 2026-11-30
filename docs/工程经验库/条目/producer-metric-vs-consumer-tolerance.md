---
schema_version: 2
id: producer-metric-vs-consumer-tolerance
kind: pitfall
risk: medium
status: verified
keywords: [depblind, 失明度量, recv_ts, scanFreshSQL, quotes_face, 虚火, 让位环, md_tick_scan, O-49710]
scope: [internal/portfolio/hunger, cmd/core/quotes_face, md_tick_scan, 依赖对失明]
summary: 失明探针的产者活性度量必须对齐消费者实际容忍窗——产者戳
  （venue ts）与收讫戳（recv_ts）语义分裂时，按错列+错窗计数把
  「消费者实未盲」的让位静默期误报成依赖对失明。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49710
  - type: doc
    ref: internal/portfolio/hunger/depcount.go
  - type: doc
    ref: cmd/core/quotes_face.go
  - type: server_fact
    source: postgres
    query: "SELECT count(*) FROM ops_event WHERE esc_class='观测盲' AND note LIKE '%scan:md_tick_scan%'"
    observed_at: 2026-11-30T04:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

`depblind` scan 族（`scan:md_tick_scan→discovery` 哨兵对）产者活性
计数=`md_tick_scan.ts > now()-10min`——ts 是 **venue 行情戳**。
消费者 quotes_face 实际容忍=`recv_ts > now()-1h`（scanFreshSQL，
本机收讫戳）。两列语义不同：ts 随 venue 时钟/让位漂移，recv_ts
随本机收讫新鲜度。

实证：REST 让位环 10-60min 静默期，ts 老化破 10min 窗 → depblind
计 prodN=0 → 「依赖对失明」虚火，而消费者 recv_ts<1h 仍认账=实未盲
（升件#49697；scanwm 水位闸同期零火佐证）。

## 根因或策略解释

「失明」的判定是**产者供给 × 消费者需求**的对账——产者活性度量
必须用消费者真正消费的那一列、那一个窗。用 venue 戳+10min 窗等于
自设了一套比消费面更严的私有判据：让位静默在消费容忍内=健康态，
探针却按更严口径报死。「度量对齐消费容忍」是依赖对探针的隐含契约，
此前只在 leg 族（10min 同腿覆盖口径）上成立，scan 族换了列忘了换窗。

## 处置

scan 族计数改 `recv_ts > now()-make_interval(mins=>60)`——与
scanFreshSQL 同列同窗（depblindScanRecvFreshMin=60 单点常量）；
depblind 报文 win 标注同步 60min。候选②「scan 族对全删归 scanwm
水位闸」被否——depblind 是通用枚举面，scanwm 是特闸，删对丢
「枚举器扫到对」自检价值。

## 证据

- commit O-49710（本批支 fix/batch-49296-49404-49710）
- internal/portfolio/hunger/depcount.go scan case + depblind.go
  depblindScanRecvFreshMin
- cmd/core/quotes_face.go scanFreshSQL（消费者容忍正本）
- internal/portfolio/hunger/depblind_test.go
  TestDepCountsScanRecvFresh（ts 陈 recv 鲜计 1、recv 陈计 0）

## 反证条件

若消费者容忍窗再放宽（如 scanFreshSQL 改 2h），depblind 60min
又成偏严私有判据——两处窗必须同改，建议后续把窗键收编单源常量
跨包共享（现分属 cmd/core 与 internal/portfolio/hunger 两包，
只能注释互引）。

## 适用边界

只管 scan 族产者活性计数；leg/subreq/signal/table/config 族各有
自家对齐口径不动。凡「探针判死」类升件，先核消费者真实容忍再
核产者度量列——列错=系统性虚火，窗错=边界虚火。
