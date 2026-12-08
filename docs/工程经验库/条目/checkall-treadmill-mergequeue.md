---
schema_version: 2
id: checkall-treadmill-mergequeue
kind: pitfall
risk: medium
status: verified
keywords: [check_all, 跑步机, merge-queue, 绿戳, check-fast, 落地sha, 工树sha, 钱径域, 分层验证, land_queue, pre-push]
scope: [scripts/check_all.sh, scripts/check_all_scope.sh, scripts/hooks/pre-push, scripts/land_queue.sh, scripts/landpipe.sh, deploy管道]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 全谱验证烧在工树 sha 上=跑步机——sha 一进 master 即废，合并点必重验，master 每前进一次票就惊一次；merge-queue 语义=工树快检证码安全（check-fast 戳），全谱判据绑落地 sha 只跑一次，验证按钱径域分层
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: ticket
    ref: O-70680
  - type: doc
    ref: scripts/check_all.sh
  - type: doc
    ref: scripts/check_all_scope.sh
  - type: doc
    ref: scripts/hooks/pre-push
  - type: doc
    ref: scripts/land_queue.sh
---

## 病灶

旧链：工树 check_all 全谱→check-green-<工树sha>→推支→land_queue
候选收→合并点对 merge sha 再跑全谱。工树 sha 合入即成祖先非
终态，全谱白烧；master 中途前进→resync 出新 merge sha→全谱
再烧——同票全谱 N 次，墙钟跑步机。

## 处置（O-70680 三件套）

- **戳分级**：`check_all.sh --fast`=工树快检（静态闸全件+测试面
  降档）→戳落 `check-fast-<sha>`（与 check-green 精确路径不撞）；
  pre-push 仅**非 master ref** 受理快戳（master ref 仍只认
  check-green——钱径红线不破）；land_queue `stamp_age_s` 候选
  面绿戳优先、快戳兜底（入列资格≠落地判据）。
- **判据绑落地**：landpipe/land_queue 落地 verify 照跑
  `check_all.sh`（无 --fast）→自动分档→戳落 `check-green-
  <merge sha>`——全谱次数=1 且绑最终形态；master 前进由队列
  resync 自吸收（态势页漂移戳随树迁零重验/码面漂移重验一次），
  不惊动票。
- **验随域分层**：`check_all_scope.sh` 钱径域
  （`internal/{risk,execution,ledger,trading}/`+`cmd/core/` 路径
  前缀）=MODE=full 无条件钉死（判定序先于 docs 桶，钱径目录内
  *.md 保守归钱径 fail-safe）；余面 scoped/merge-scoped/
  script-light/docs-only 分层——非钱径票墙钟<10min 目标。
- **--fast 降档纪律**：full 类变更面→变更 .go 目录包集定向测
  （fast-scoped，无闭包/恒测册——工树快检只证码安全）；零 .go
  面=fast-nogo 免测留痕（静态闸已全跑）；CHANGED 空集
  （FORCE_FULL/无 merge-base/scope 判定兜底）**不降档退全谱**
  ——过验非欠账，快检只许降 scope 实算出全档的面；bridge-audit
  豁免（~250s 只读审计，落地 verify 照跑不省判据只省工树墙钟）。

## 证据

- check: `bash scripts/check_all_scope_test.sh`（钱径域锚全过）+
  `bash scripts/land_queue_test.sh`（159 案）+`bash scripts/
  landpipe_test.sh`（105 案）零回归
- result: 本票自身首践——check_all --fast mode=script-light 绿→
  check-fast-16331cacd 戳→pre-push 非 master ref 首受理快戳
  推送放行（merge-queue 语义首次实证）
- ref: O-70680 / commit 16331cacd

## 反证条件

若 land_queue 合并点 verify 改为消费 check-fast 戳或跳过
check_all——merge-queue 语义即破，钱径判据须回钉 check-green。
`stamp_age_s` 快戳兜底只影响**入列资格**，合并点 `_FAST` 快径
仍只认 `check-green-$LAST_TIP` 精确文件（快戳不触快径）。

## 适用边界

只覆「支→合入」验证链；CI 服务端 required-check 仍绑 commit
SHA 全谱兜真伪（本地豁免不移判据只移租金）。钱径票（动
internal/{risk,execution,ledger,trading}/cmd/core）落地 verify
仍 MODE=full 全谱——分层不降级钱径红线。

## 伴生量表（T-0332）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：管道机制件非探测面——复发观测=同票 check_all 全谱
  执行次数（戳面 .mode+ops_event verify 分步行可查）、非钱径
  票工树墙钟分布，归管道面既有量表。
