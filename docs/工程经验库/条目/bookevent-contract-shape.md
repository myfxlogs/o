---
schema_version: 2
id: bookevent-contract-shape
title: 簿记契形错位——事件写了但机制不消费（三犯元教训）
kind: pitfall
risk: high
status: verified
keywords: [ops_event, 簿记契形, seat, event, note正则, 机制失明, 落成, 销案,
  pipewatch, desklife, review_pass, fail-silent, O-70290]
scope: [ops_event簿记面, pipewatch落地配对, desklife销票闭环, review_pass闸, 验证判读]
summary: ops_event落行≠机制消费——每个消费机制只认精确seat×event×note
  正则契形，凭语义造词=行落账但机制失明；三犯实证(落成契形/销案契形/
  .mode验证判读)同会话连发，戒律=落账前先grep消费方源码确认三要件
first_seen: 2026-12-06
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: doc
    ref: docs/工程经验库/条目/review-sha-drift-ancestor-semantics.md
---

# 簿记契形错位——事件写了但机制不消费（三犯元教训）

## 坑形

ops_event 落行≠机制消费。每个消费机制（pipewatch 落地配对/desklife 销票闭环/review_pass 闸）只认**精确契形**（seat×event×note 正则三元组）。契形错一个字面=行落账但机制失明，票/事悬而不闭——账面「做了」而系统「没发生」。

## 三犯实证（同会话 2026-12-06）

1. 落成簿记误用 `event='落成'`——pipewatch 只消费 `event='落地'`+note「落成」前缀，五票挂「复审过」不销屏
2. `.mode` 侧车文件误当绿戳主文件——验证判读凭文件存在非原文「全链绿」行，70220 假报戳备
3. 销案用 `seat=处置席 event='销案'`——desklife 只认 `seat=落地件 event=处置 note='工单#N 销——'` 契形，11 票 desk 不闭合

## 根因

簿记人凭「语义差不多」造词，不查消费方正则。消费方 fail-silent（不消费也不报错）——错位无报警，积成悬案才被发现。

## 戒律

- 落任何簿记行前：**先 grep 消费方源码确认 seat/event/note 三要件精确契形**，禁止凭语义造词
- 成例检索词：`desklife_landing.go`（销票）、pipewatch ledger()（落地配对）、scripts/review_pass.sh（复审）
- 验证判读：以日志原文关键行（「全链绿」）为准，文件存在性不作数
- 新机制设计诫：消费契形 mismatch 应升件（fail-loud）非 silent——70270/53498 施工面参照

## 入仓注记（O-70290）

本条目初稿被会话误写 /opt/o 主树（部署树戒律违例——码面改动一律
worktree），2026-12-07 经 O-70290 工单正当径落 docs/工程经验库/条目/
正规位并补 schema_version:2 frontmatter（kbgen 解析必需件）。
