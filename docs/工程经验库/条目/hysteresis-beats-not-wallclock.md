---
schema_version: 2
id: hysteresis-beats-not-wallclock
kind: pitfall
risk: medium
status: verified
keywords: [滞回拍数, 指纹闸帧频, 墙钟强度, 语义口径, gaugeDue, NextTier, up_hold_beats]
scope: [evidence_ladder/任何 gaugeDue 纹闸驱动量表的消费面, 滞回/连续N拍判据设计]
summary: 量表帧频由指纹闸驱动（证据微变即报）而非名义拍节——evidence_ladder 名义 20h 拍但生产实测 ~5min/帧，「连续 N 拍」滞回确认墙钟强度 ≪ N×20h 直觉语义；判据语义合规但消费/验收时须按实际帧频折算。
first_seen: 2026-12-05
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: ops_event
    ref: "prod evidence_ladder #60576/#60587/#60592 连续帧间隔 4.6-5.0min（mr 字段微变即指纹变→每拍落帧）"
  - type: doc
    ref: "cmd/core/evladder_note.go evlHistory 末 12 行窗——12 行≈1h 墙钟非 12×20h；docs/designs/evidence-ladder-acceptance.md §5 差异矩阵 #5"
repro_or_symptom: "gaugeDue 纹闸语义=『证据变=纹变自报』：慢变量量表名义拍节 20h，但只要任一入纹字段微变（如 mr 随快照漂移），每拍循环（~5min）都会落帧。下游『连续 UpHoldBeats=3 拍』滞回确认因此墙钟≈15min 而非预期 60h——canonical 拍数语义在案且实现合规，但『N 拍≈N×拍节』的墙钟直觉不成立。"
fix_and_prevention: "①滞回/连续确认类判据设计时显式二选一：拍数语义（帧史驱动，帧频不保证）或墙钟语义（ts 差判），写进 canonical 不留给直觉；②验收/消费面读『连续 N 拍』时先核实际帧频分布；③审计面如实出帧频事实（evl_accept frames 计数字段），语义缺口列 canonical 差异矩阵不归咎实现。"
---
# 滞回拍数≠墙钟强度——指纹闸帧频驱动的语义漂移

（见 front matter；本条由 O-60490 验收审计生产帧取证触发——evidence_ladder
名义 20h 拍实测 ~5min/帧，「连续 3 拍」≈15min。判据层零违规；属
canonical 拍数语义与墙钟直觉的口径缺口，列 acceptance §5 #5 在案。）

**裁定落地（O-70500，2026-12-07）**：业主裁定滞回改墙钟语义——升档判据
=连续建议≥目标档且首末帧墙钟跨度≥`evidence.ladder.up_hold_hours`(=48h
热调），连拍数退为注记位非判据；降档单拍直通不动。实现=
`evladder.HoldWin{Frames注记,SpanS判据}`+`evlHistOf` 帧史墙钟复算
（beat 与 evl_accept 审计同窗同语义）。拍数语义教训仍有效：任何
「连续 N 拍/事件」判据先核驱动面帧频再定量纲。
