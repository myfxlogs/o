---
schema_version: 2
id: nudge-default-owner-is-architecture-debt
kind: pitfall
risk: medium
status: verified
keywords: [ticket_nudge, dispatched, 责任归属, 公池, WIP-blocked, CTO默认债, 催办哨, assignee]
scope: [票据责任链, 催办哨, 公池派单, WIP 判定]
summary: 催办哨对 dispatched 固定归派单席（CTO）=把「已派未接」全转成派单席默认债——违背事件驱动架构（派后责任在 assignee）。判式：assignee 非空归被派席；assignee 空=公池径按施工面 WIP 判责——有空席催空席、双席满 WIP 记 WIP-blocked 只落快照零催办（blocked 非欠债不归责）、空席不领超长窗才疑「无法领」面升派单席裁决。凡「默认归属某席」的责任链设计先问：该状态下责任真在此席吗？
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: task
    ref: O-99750（ticket_nudge_watch dispatched 固定 who=CTO 根修——assignee/公池空席/WIP-blocked/CTO 升级四分支）
  - type: charter
    ref: 总工办编制.md（事件驱动——派后责任在 assignee；CTO 只处理派单质量/优先级冲突/WIP 例外授权）
---

## 病灶形状

`ticket_nudge_watch.sh` 状态→责任人映射表里 `dispatched) who=CTO` 一行硬编码——编制令 2026-12-09 把派票签字权迁 CTO 后，顺手把「催办归属」也锚在了 CTO。后果：公池票（assignee 空、广播先取先得）超时未领 → 每 90min 轰炸 CTO，而真正的责任面（空席施工席）零感知；双席满 WIP 时更荒诞——物理上无人能领，催办照发。

## 判式

- **责任归属先问「此态下债主是谁」**：dispatched+assignee=被派席欠「接票」债；assignee 空=公池集体欠「有人领」债，催办对象=当时空闲的施工席。
- **WIP-blocked ≠ 欠债**：资源占满导致的不可领是排队事实不是失职——只落快照/量表体现，零催办零归责。催 blocked 件=向无能为力者催债。
- **「无法领」才升级裁决席**：空席在册而长期无人领=spec 不清/优先级不明/依赖未决的机械代理面——此时才归派单席（派单质量域）。普通超时永不默认归派单席。
- **冷却键按「票×态」不按目标**：多空席同轮各收一条属一次判责的扇出，不是多次轰炸——幂等防轰炸按判责轮次计。
