---
schema_version: 2
id: probe-family-liveness-vs-blindness
kind: pitfall
risk: medium
status: verified
keywords: [depblind, premise_dead, 观测盲, 族死, template_ref, retired, deadStrategyTemplates, 断流簇, flap, OKX公共WS簇, feedEscCheck, 同根面]
scope: [internal/portfolio/hunger, cmd/core 断流升件, fin_strategy template_ref, 探针质量]
summary: 探针报「失明/前提死」前先判消费族活员——族死（有退役行∧零活员）
  ≠眼瞎，eval 零产=正常态非失明；族死谓词单源 deadStrategyTemplates
  （premise_dead 与 dep_blind 同吃，-/_归一双侧比）；断流面同根簇
  ≥2 面同死并一升件消 flap 簇逐件浪费。
first_seen: 2026-11-29
last_verified: 2026-11-29
skills: []
evidence_refs:
  - type: lesson
    ref: fin_eng_lesson#97 signature=升件:观测盲:signal:basis_ann→quarter_basis_long
  - type: commit
    ref: O-46378
  - type: doc
    ref: internal/portfolio/hunger/desklife_premise.go:156
  - type: doc
    ref: internal/portfolio/hunger/depblind.go:159
  - type: doc
    ref: cmd/core/feed_esc_faces.go:14
  - type: server_fact
    source: postgres
    query: "SELECT template_ref,state,count(*) FROM fin_strategy GROUP BY 1,2"
    observed_at: 2026-11-29T03:50:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

探针质量三连假报/浪费（O-46378 工单面）：

1. **dep_blind 误报观测盲**：signal 对产者鲜+消费者 eval 近窗零即报
   「依赖对失明」——但消费者 template_ref 族 `fin_strategy` 全退役
   （`quarter_basis_long`/`perp_quarter_spread` 各 6/6 retired）时
   eval 零产=族死正常态，非失明。lesson#97 实证
   `signal:basis_ann→quarter_basis_long` 连环误报。
2. **premise_dead 部分退役误中**：`dir_perp_mom` 209 退/182 活被
   「任一退役即中」误判族死（#39747-40070 连环假报，f246e11ed 已修
   活员排他——本票抽单源复用）。
3. **断流 flap 簇逐件浪费**：OKX 公共 WS 单连接面（okxws WS 行情/
   funding WS/买五档 depth5/行情 ticks(OKX)）连接抖动→同根面同分钟
   成对 flap（11-26~11-28 实证每簇皆对），逐面升件+逐面复绿=唤知拍
   成本浪费（okx-ws-flap-triage canon 判读口径已钦「簇归票消根」）。

## 根因或策略解释

「族死」与「眼瞎」是两个正交判据被探针混为一谈：dep_blind 只对账
产者↔消费者行数，从未问「消费者族还活着吗」；fin_strategy.template_ref
族死语义=有退役行∧零非退役行（NOT EXISTS 活员排他），零行族（从未
建仓研究臂）不在死集=dep_blind 对其失明照报不误吞。断流面判死按面
独立评，无「同根同死域」聚合维度——同连接四面齐死被当四个独立故障。

## 处置

- **谓词单源**：`deadStrategyTemplates`（desklife_premise.go）=
  `SELECT DISTINCT replace(template_ref,'-','_') … state='retired'
  AND NOT EXISTS(活员)`——premise_dead 兜底径与 dep_blind 消费者族
  活性闸同吃，禁两套判据分叉。活员排他**双侧归一比**（replace 两侧
  同 `-`→`_`）——输出键已归一，raw 比会在「foo-bar 全退+foo_bar
  有活」跨记号同族案误判族死（现网各族单记号未现分裂=防御性对齐）。
- **dep_blind 闸**：signal 对 blind 在案且 `!consumerAbsent` 时查
  `dead[归一(consumer)]`→命中落「依赖对豁免」行（理由键
  `consumer_family_retired`）免报不升件；零 fin_strategy 行族不在
  死集=照报（族死须退役实证非缺席推断）。
- **断流簇并**：`compBeat.root` 簇键（OKX公共WS簇=四面）——簇内同死
  面 ≥`escClusterMinFaces`(=2，钉死判据：实证同死谱恒=2，N=3 永不触发
  空转)→整簇并一升件（scope=簇键 note 列同死面）；簇活期死面不逐面
  火，未达阈/单面死逐面原判，簇散后逐面径复岗。判据按**同根簇**非
  spec 建议的同窗同面≥N——实证 flap 跨面同分钟，面级 24h 去重永不
  凑阈，簇判才对症（偏差已载回执）。

## 证据

- check: `go test ./internal/portfolio/hunger/` 绿——
  `TestProbeDepsRetiredFamilyExempt`（退役族对豁免行+活族对照报）、
  `TestFeedEscCluster`（簇并一升件/复绿行携簇#id/单面死逐件径三场景）
- result: hunger 全包+cmd/core feed_esc 双测绿；check_all 全链绿戳在案
- ref: O-46378；`deadStrategyTemplates`/`depExemptRow`/
  `feed_esc_faces.go` feedEscCheck

## 反证条件

- check: 消费者族有活员（state<>'retired' 行在册）而 dep_blind 仍落
  `consumer_family_retired` 豁免行
- falsifies_when: 上条件成立 → 死集谓词漏活员排他或归一键撞名，
  本条「族死=零活员」判据失效须重审

## 适用边界

- 族死判据只认 `fin_strategy`（真仓策略册）——研究臂/假想卡零仓
  模板不在册=永不判死，其失明照报（有意收窄非漏判）。
- 簇并只聚合 `root` 非空面（现仅 OKX公共WS簇四面）；MT5 桥行情等
  单面域不簇——异根因不并件。
- template_ref 跨 `-`/`_` 记号分裂族未现于现网（实测枚举各族单记号）
  ——双侧归一比为防御性对齐，若未来真分裂须复核归一键冲突面。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：判据修正在探针码面+锚测钉死，复发闸=
  depblind/desklife/feed_esc 三测随 check_all 全链跑；ops_event
  「依赖对豁免 reason=consumer_family_retired」行率可作事后巡检
  但无现成 gauges 表适配，产线巡检面另立不属本票窄域）
