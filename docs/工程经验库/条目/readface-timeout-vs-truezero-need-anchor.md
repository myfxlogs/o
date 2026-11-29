---
schema_version: 2
id: readface-timeout-vs-truezero-need-anchor
kind: pitfall
risk: medium
status: verified
keywords: [ops_esc_pending, 读径, 超时, 真零, 对拍锚, pend, 唤起行, dispatch, 读败, O-48898, 轮285]
scope: [scripts/cognition, ops_event读面, 唤起-会话闭环]
summary: 读面超时/读败与「真零」不可分=信号静默误判——读数面须
  随唤起行携对拍锚（dispatch已算计数 pend=N），会话读数对拍
  不符即按读败处置，不把「读不出」当「没有」。
first_seen: 2026-11-29
last_verified: 2026-11-29
skills: []
evidence_refs:
  - type: commit
    ref: O-48898
  - type: doc
    ref: scripts/cognition/dispatch.sh
  - type: doc
    ref: scripts/cognition/runbook.md
  - type: server_fact
    source: postgres
    query: "SELECT id,note FROM ops_event WHERE event='唤起' ORDER BY id DESC"
    observed_at: 2026-11-29T22:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

工单#48898：唤知会话扫信号面 `ops_esc_pending` 读超时（轮285
三连 >20s）——超时下会话无法区分「读径断了」与「真零未决」，
若按零处置=信号静默漏网；若按有处置=空唤浪费。读面无自证锚。

## 根因

读数消费面缺**对拍参照**：dispatch 拍前已成功算出 pending 计数
（N=count(*) FROM ops_esc_pending，同 SQL 会话要跑的），但该值
不随唤起行下发——会话冷启动只能盲读，读败时无基线可比。

## 判据/修法

- **唤起行携对拍锚**：dispatch.sh 唤起 note 加 `pend=$N`（零新
  器官零新查询——复用拍前已算值）。会话扫信号后 count(*) 对拍：
  读超时/读败/返零而 pend>0 → 读径断非真零，按读败类处置；
  pend=0 时拍间新件不构成读败证据（时序漂移界）。
- **设计律**：「A 算 B 用」的数，B 拿不到 A 的中间值=每次重算
  且败时无锚——凡唤起因携机器已算事实（计数/水印/指纹），
  消费面对拍是最便宜的读径自证。
- **验收**：唤起 note 含 pending 计数且 runbook 契约载明对拍
  处置径（读不出≠没有）。
