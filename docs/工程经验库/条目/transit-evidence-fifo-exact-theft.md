---
schema_version: 2
id: transit-evidence-fifo-exact-theft
kind: pitfall
risk: critical
status: canon
keywords: [transit intent, venue bill, FIFO 抢证, 精确匹配, 旧 intent, stuck, 部分额吞证, 重归因, type75, earn_deposit]
scope: [fin_transit_intent, fin_venue_bill, bucket_mirror, settleTransitVenueEvidence]
immune_layer: [canon, 机制防呆]
summary: venue 凭据分配按 intent 时序 FIFO+部分额吞证——最老 stuck intent 在 24h 窗内把新 intent 的同额精确 bill 当部分凭据消费（#49 抢 #61 type75 实证）；根修=凭据中心全局两阶段匹配（精确/近精确优先+时距 tie-break→部分额 FIFO 兜底）+错配每拍重归因自愈+ops_event 审计锚
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: incident
    ref: ops_event intent#61 decision#36345 earn_deposit okx:trading→okx:earn 54.91871434728341 dst_settled=0——bill 23963052 type75 -54.91871434 被旧 stuck intent#49（amt=118.61075054）部分额吞证（2026-12-09 取证）
  - type: commit
    ref: O-71140 fix/o71140-transitmatch
---

## 病灶（FIFO 凭据分配凌驾精确匹配）

`settleTransitVenueEvidence` 旧径按 `openTransitIntents` 的
`initiated_at` 序逐 intent 分配 `fin_venue_bill` 凭据，且
`allocateTransitEvidence` 允许「abs≤need+0.5」的部分额吞证——
最老 stuck intent（#49，12-08 发起 amt=118.61）的 24h 证据窗
覆盖新 intent（#61，12-09 发起 amt=54.92）的全部 bill；#49 dst
缺口 118.61 先到先得，把 #61 的 type75 -54.92 精确凭据当部分
额消费，#61 `dst_settled=0`→partial→压制对账升件。钱已到终户
（cashflow 已投影 earn +54.92），账说没到——与
transit-netbucket-attribution-blind 同族「结清证据归因错配」，
但病灶在**凭据分配序**而非证据源缺失。

## 根因

分配序=发起时序先到先得，精确同额匹配不构成优先权——FIFO 只
在「同候选难分」时才该做次序，不得凌驾精确匹配。旧 intent 的
模糊缺口（需凑 118.61）与新 intent 的精确凭据（恰 -54.92）在
同一候选池竞争，先到者通吃。

## 处置（两阶段全局匹配）

`settleTransitVenueEvidence` 重写为凭据中心全局匹配：

- **阶段一 精确/近精确**：bill `|bal_chg|≈intent.amt`（≤tol）
  候选对全枚举，按 `|bill.ts−initiated_at|` 时距升序→bill.id→
  intent.id 定序贪心分配——同额并发各归其时刻最近凭据，一 bill
  一户一证、一侧一证即满（same 账 side=2 双归两侧）；
- **阶段二 部分额 FIFO**：阶段一未满足的剩余缺口走旧
  `allocateTransitEvidence` 语义原样（0.5 尘埃界/窗双界），
  `used`=冻结∪阶段一已配∪本拍已耗——跨 intent 复用硬约束不变；
- **重归因自愈**：open/partial/stuck（72h 证据界内）凭据每拍
  全量重算，closed/超龄 stuck/无凭据型 intent 的已存证据=冻结
  锁定不参竞；错配随拍释放归正，`id 集有落出`（old⊄new）才落
  `ops_event 量表 transit_reattr` 审计行（old→new 全字段）——
  纯增量补证与首归因不审不刷行；
- **last_evidence_at 修正**：改按最终归因 id 集的 bill.ts 取
  max——阶段一精确件不经 allocate 的 last 回传，迟到精确归因
  也要续 stuck 宽限锚命。

约束全保：bill 跨 intent `used` 独占、op/type/账户方向语义、
24h/72h 界桩、stuck 凭真凭据可复活闭环、不得用未来无关新事件
顶名。

## 验收锚

- TestTransitEvidenceExactMatch49_61：#35/#49/#61 三 intent 精确
  复刻——各归己 bill、跨 intent 复用零命中
- TestTransitEvidencePartialOnlyWithoutExact：并发同向同 type——
  无精确候选的最老 intent 阶段二吃部分额，不抢有精确候选者的 bill
- TestTransitEvidenceSameBillDualSide：funding 直购 75 一账双证不回归
- TestTransitEvidenceReattrAudit：错配重归因自愈+transit_reattr
  审计行 old→new 换手证据

## 伴生量表（T-0332）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：重归因审计面=ops_event `ticket='transit_reattr'` 行
  自证（append-only 事实账即量表），常态应为零行——出现即
  错配事件已自愈留痕，量测需求归 ops_esc 信号面另议。

## 适用边界

- 匹配精度=tolerance（产线 0.01）内「同额异事件」概率≈0 的假设
  ——同窗同额真并发靠时距 tie-break 分，极端同刻同额仍可能错配，
  但错配可被下一拍重归因自愈+审计兜底；
- `src_settled/dst_settled` 取 `max(旧值,凭据和)` 单调不回退——
  守恒镜像径与 venue 凭据径是同一物理到账的互替证明非加和，
  且凭据出窗老化不得回吐已结；
- 冻结集（closed/超龄 stuck）证据锁定——若其凭据本属他 intent
  的错账，须人工定性不参竞（存量处置同 transit-netbucket 律）。
