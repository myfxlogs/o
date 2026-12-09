---
schema_version: 2
id: dcd-directionstack-uly-dialect-blindness
kind: pitfall
risk: high
status: verified
keywords: [dcd, directionStacked, uly, 方言, BTC-USD, BTC-USDT, duplicate_direction, fin_proposal, fin_strategy, O-71150, audit_1209]
scope: [internal/research/dcd/eval.go, internal/research/dcd, fin_proposal, fin_strategy, DCD同向闸]
mech: [名册盲]
immune_layer: [机制防呆]
summary: DCD单uly方向不叠闸用原始uly做inst_id前缀匹配——产线uly=BTC-USD/ETH-USD指数名而proposal/strategy inst_id=BTC-USDT-*产品键方言，前缀LIKE结构性失明=同标的同向第二单穿透duplicate_direction闸；修法=抽ulyInstCands单源方言链,SpotPx取价与directionStacked匹配同源
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [dcd评估, duplicate_direction, 提案去重, uly方言]
evidence_refs:
  - type: ticket
    ref: O-71150
  - type: doc
    ref: 升件#98447
  - type: doc
    ref: internal/research/dcd/eval.go
---

## 事实/症状

生产审计升件 #98447 核成立：`directionStacked` 以原始 uly（产线 `md_dcd_product` 常见 `BTC-USD`/`ETH-USD` 指数名）做 `inst_id=$1 OR LIKE $1||'-%'` 前缀匹配，而 proposal/strategy 的 inst_id 是 `BTC-USDT-261101-92000-C` 类产品键——`BTC-USD-%` LIKE 模式在第 8 位要 `-` 实得 `T`（`BTC-USDT`），结构性零命中。同标的同向第二个 `dcd_call/dcd_put` 可被评估枚举假放行。当前有 DCD 真仓在场，非纯研究面问题。

## 根因或策略解释

同文件内两条消费径方言处理分裂：`SpotPx` 取价早已实现 uly→uly+T→uly+T-SWAP→uly-SWAP（含 USDG→USDT 变体）候选链归一（`BTC-USD`+`T`=`BTC-USDT` 字符串技巧），`directionStacked` 却直接拿原始 uly 做 SQL 前缀匹配——**同一文件两套方言逻辑，后写的闸没跟上先写的取价**。`-%` 边界本身是对的（防 `BTC-USD%` 误吞 `BTC-USDT`/`BTC-USDG`），错在根本没做 USD→USDT 方言归一。

## 处置

- 抽 `ulyInstCands(uly)` 单源候选链 helper（SpotPx 原逻辑原样上移，取价序零改）；
- `directionStacked` 匹配键=候选链剥 `-SWAP` 尾去重得标的对前缀集（`BTC-USD`→`{BTC-USD,BTC-USDT}`，`BTC-USDG`→`{BTC-USDG,BTC-USDGT,BTC-USDT}`），SQL 改 `EXISTS unnest($2::text[])` 双形态 `inst_id=k OR LIKE k||'-%'`；
- 闸语义零放宽：仍是「同标的同向在途=叠」，只修方言失明；不同方向/不同标的/退役行语义原样。

## 证据

- check: `TestAuditDirectionStackedNormalizesUlyDialect`（audit/1209-evalenum RED 锚 e980a4389 cherry-pick 复用）——修前 FAIL 复现穿透，修后绿
- check: `TestDirectionStackedUlyDialectMatrix` 八案——提案/策略两源、fin_proposed/fin_armed 在途、fin_retired/retired 策略不挡、方向互斥、BTT 不误伤、USDG 变体、USD 方言产品键命中
- ref: O-71150 commit（fix/o71150-dcd-uly-dialect）

## 反证条件

- check: 产线评估枚举对同标的同向第二单仍产出非 duplicate_direction 放行裁决
- falsifies_when: 新 uly 方言（如 USDC 计价产品族）出现而 ulyInstCands 未覆盖——当前覆盖面=SpotPx 既有候选链全集，新增方言必须先扩 helper 再谈消费

## 适用边界

匹配方向单向：USD/USDTG 指数 uly→USDT 产品键（产线实证方向）；反向（USDT uly→USD 产品键）不在既有方言集。跨计价币族（BTC-USDC 产品）未覆盖——非 SpotPx 既有方言，同源原则不臆造。okxws subscribe/dcd_paper 另有 regexp_replace 单映射方言（语义不同=确定性单射非候选链），不在本 helper 消费面。

## 伴生量表（T-0332 强制）

- gauge_name: dcd_directionstack_dialect_miss
- class: 谱系待归
- query: SELECT count(*) FROM fin_proposal a JOIN fin_proposal b ON b.direction=a.direction AND b.state IN ('fin_proposed','fin_armed') AND a.state IN ('fin_proposed','fin_armed') AND a.id<b.id AND split_part(a.inst_id,'-',1)||'-'||split_part(a.inst_id,'-',2)=split_part(b.inst_id,'-',1)||'-'||split_part(b.inst_id,'-',2) WHERE a.created_at>now()-interval '7 days'
- threshold: 0（复发=同标的对前缀同向在途提案并存=穿透实证；口径=产品键前两段对前缀，USD/USDG 方言对穿透低估——指示性量表）
