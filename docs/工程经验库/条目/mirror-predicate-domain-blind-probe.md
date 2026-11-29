---
schema_version: 2
id: mirror-predicate-domain-blind-probe
kind: pitfall
risk: high
status: verified
keywords: [fin_opp_eval, qEvalFresh, 投影谓词, 镜像盲, breed_stall, md_eval_pulse, projector, 谓词域外, 误火, O-48087, O-36961, T-0485]
scope: [internal/projector, internal/portfolio/hunger, SG镜像表读面, 探针读源选径]
summary: SG 镜像表带投影谓词≠全量镜像——谓词域外行结构性恒零，
  探针读镜像判「零产出」=结构性误火；活性/产出判据须读谓词城外
  全量聚合面（md_eval_pulse=T-0485 设计消费面），勿把「镜像滞后」
  与「谓词滤空」混为一谈——先定量滞因（进程活否/水印陈度/谓词
  在册）再定读源归属。
first_seen: 2026-11-29
last_verified: 2026-11-29
skills: []
evidence_refs:
  - type: commit
    ref: O-48087
  - type: doc
    ref: internal/projector/mirror.go:45
  - type: doc
    ref: internal/portfolio/hunger/breedstall.go
  - type: doc
    ref: migrations/fin_0148_eval_pulse.sql
  - type: server_fact
    source: postgres
    query: "SELECT count(*),max(ts) FROM fin_opp_eval（SG镜像 vs OCI正本 872588 行对拍）"
    observed_at: 2026-11-29T13:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

工单#48087：SG `fin_opp_eval` 28311 行（max_ts 08:28）vs OCI 正本
872588 行（max_ts 12:49）——表面像桥滞后，breed_stall 探针对
`funding-extreme-fade`（11-28 起 OCI 产 1437 行）读 SG 镜像判
`evals=0` 误火升件 #48037-39。

## 根因

**非滞后、非断供，是投影谓词滤空**。三层叠加：

1. `qEvalFresh`（internal/projector/mirror.go）投影谓词：eval 仅当
   `EXISTS fin_proposal(eval_id)` ∨ `EXISTS fin_strategy(state<>'retired'
   ∧inst/template/direction 匹配)` 才投 SG——O-36961 设计：dirEntryGate
   只消费「已立项/在册策略」的 eval 臂行，pre-strategy 评估臂产出
   **结构性永不投影**（设计内，非 bug）。
2. SG `fin_opp_eval` 还是**自然键单行 upsert 镜像**（uEval 同键覆写
   最新 ts）——非全量行镜像，count 语义=在册键数非行数。
3. breed_stall 探针（O-39330 族卡断流）把镜像当全量读面判「产出已立」，
   命中谓词域外=恒零误报。

票面定量滞因三问的答案：projector 活跃（OCI 重启后「对账毕 活跃集
222 inst」在案）、水印无滞（谓词在册非追不上）、断供无——**真凶=
谓词域外读面盲**。

## 判据/修法

- **读源选径**：产出/活性判据读**谓词城外全量面**。`md_eval_pulse`
  （fin_0148/T-0485，projector 自 md fin_opp_eval 全量聚合写 SG）
  表注释明载「镜像谓词域外的活性判据面」——行存在=eval 曾产出，
  与镜像 count>0 语义同构；读败须 err 上抛 fail-closed 不静默。
- **先定量滞因再定读源**：票面修法候选①「桥滞因根查追平」的前提
  是滞后——证伪后走②变体（探针读面改真源派生面），勿盲目放宽
  投影谓词（放宽=SG 镜像体积爆+dirEntryGate 消费域污染）。
- **同类排查面**：凡读 SG `fin_*`/`md_*` 镜像表判「零产出/零活性」
  的探针，先查该表 projector 谓词（q*Fresh/q*Dual 族）与 upsert
  键形——「镜像有行」≠「源有行」，「镜像零行」≠「源零行」。
- **回归锚**：`TestBreedStallPulseMirrorBlind`（pulse 在册+镜像零行
  →不升件）。
