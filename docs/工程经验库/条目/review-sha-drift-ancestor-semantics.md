---
id: review-sha-drift-ancestor-semantics
title: 落地配对「复审sha=候审sha」死板相等误判——祖先语义根修，真无关仍拒（O-70260）
kind: pit
date: 2026-12-06
source: 工单O-70260 pipewatch review_sha_drift 判据根修——O-70200 实票复审 sha≠候审 sha 被误判滞留
---

# 「sha 相等」把「内容被复审覆盖」误读成「sha 字面相同」——ff 链移位常态下必然误判

**病灶**：`land_queue.sh review_ok` 与 `deploypipe.sh review_ok`
两处落地配对闸都要求 `复审过 sha=<候选尖全40sha>` 字面相等。
直部署律下多票并行 ff 链 rebase/merge 移位是常态：复审钉的是
**当时的支尖**，此后机械重并/rebase/续行把候选尖推到新 sha——
复审行 sha≠新尖→`review_sha_drift` 拒。O-70200 实票：复审
sha=7308f98b9（rebase 后尖）vs 候审 sha=95772aa2e（rebase 前尖），
被判漂移滞留数日后人工介入才落。**判据把「复审未覆盖」与
「尖已移位但内容仍被覆盖」混为一谈**——前者该拒，后者误杀。

**修法（祖先语义）**：可接受复审 sha 集=候选尖本体+关联支复审
行中经 `git merge-base --is-ancestor <复审sha> <候选尖>` 证成
的祖先 sha——复审钉的内容在候选尖祖先链上=复审覆盖成立即合法。
两件实现要点：
- `land_queue.sh`：`review_ok_shas` 助手（支名词边界关联闸形
  复审行→DISTINCT sha→逐枚 git 祖先证），结果集 `ROK_SHAS`
  全局贯通 review_ok 三处闸查询+review_diag rc4 同口径复用
  （same_seat/drift 分诊不另造判据）。
- `deploypipe.sh`：review_ok 签名扩 `$br $sha`，字面尖快径先
  试，未中走支关联复审 sha 祖先枚举。
- fail-closed 向不变：sha 不在仓/git 证败/支名失配=不入集=
  退字面尖旧径；**复审 sha 与候选尖无关（非祖先非本体）仍判
  review_sha_drift 拒**——O-70260 桩测双案实证（祖先放行落成/
  无关拒+漂移分诊因在账）。

**推广一（钉值语义先问「钉的是什么」）**：凡「行内 sha 字段 vs
当前尖」相等性闸，先分三种钉法——字面钉（必须相等，如
idempotency 键）、内容钉（祖先/包含即合法，如复审覆盖）、
时点钉（窗口内即可，如戳龄）。用错钉法=把合法移位判漂移，
或把真漂移放进来。本案=内容钉误用字面钉。

**推广二（分诊与判据同源）**：review_diag 的 same_seat/drift/
format/absent 四分必须与 review_ok 共用同一可接受集（ROK_SHAS
全局传递）——判据改而分诊不改=拒因说谎（会把「祖先合法但席
撞」误报成「sha 漂移」误导处置方向）。

**反证条件**：若未来复审契约改为「复审行必须钉当前尖且禁
rebase 后复审」（流程面消灭移位），字面相等可回摆；或 git
祖先证被证明在并发 fetch 下不可靠（本件 merge-base 读本地
对象库，fetch 竞态下 sha 缺席=fail-closed 退旧径不误放）。

## 证据

- check: `bash scripts/land_queue_test.sh`（143 案）+ `bash scripts/deploypipe_test.sh`（22 案）
- result: 祖先复审 sha 放行落成×2 径；无关 sha 仍拒+因=review_sha_drift 分诊在账；全案绿
- ref: scripts/land_queue.sh review_ok_shas/ROK_SHAS、scripts/deploypipe.sh review_ok($br,$sha)

## 适用边界

- git 对象库可达的 sha 祖先判定；复审关联键=支名词边界（同
  aseat 取行口径）——支名改名/复审行缺支名的旧行不入祖先
  候选集（保守向，与旧径同拒不回归）。

## 伴生量表（T-0332）

- gauge_name: ops_event 落地拒 因=review_sha_drift 计数
- class: 落地管道拒因
- query: SELECT count(*) FROM ops_event WHERE event='落地拒' AND note ~ '因=review_sha_drift' AND ts>now()-interval '7 days'
- threshold: 周计数>0 且复审 sha 实为祖先=判据复发警（修后应趋零——真无关拒除外）
