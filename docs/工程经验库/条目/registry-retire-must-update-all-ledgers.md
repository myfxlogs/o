---
schema_version: 2
id: registry-retire-must-update-all-ledgers
kind: pitfall
risk: high
status: verified
keywords: [nerve_registry, unit_registry, nerve_dead_crit, dispatch退役, census, beat_src, freeze_gate, wakebus, unit_state_drift]
scope: [神经普查, 单元差分探针, 登记册一致性, 退役单元]
summary: 单元退役是三册联动事件——ops.unit_registry（期望态）、ops.nerve_registry（活性判据 beat_src）、beat 生产者（headless upsert 源）必须同窗对齐。unit_registry 先钉 not-found=有意退役而 nerve_registry 仍 crit+headless beat_src=永不再产的搏源→census 恒 stale→nerve_dead_crit 每拍假火（O-99790 实证 #100043/#100618 连发）；freeze_gate 救不了结构性退役（autonomy.enabled=true 时不豁免）。退役正解=nerve_registry 该神经 beat_src→none（vital=na 剔出死判保在册透明，fin_0344 同例）+desc 钉退役归属与继任链；jsonb_array_elements 按 id 改字段不重写全数组。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: task
    ref: O-99790（unit_registry 已钉 o-cognition/o-worker dispatch not-found 退役 vs nerve_registry 仍 crit 登记——COGDSP/WRKDSP 末搏 12-08 静默 ~35h，nerve_dead_crit #100043 20:27Z/#100618 00:16Z 连发；fin_0390 修复）
---

# 退役单元=三册联动事件（登记册漂移→判据永假火）

**坑形**：建制面有三份「谁活着」的账——`ops.unit_registry`
（unit_watch 实查差分期望态）、`ops.nerve_registry`（census 活性
判据：beat_src/period/crit/freeze_gate）、beat 生产者本身
（headless upsert/ops_sig/roster 行）。单元退役只改第一份，
第二份还按「应有搏」判死——**beat_src 指向永不再产的源=判据
结构性恒红**，不是数据陈旧是登记失真。

**判别**：`nerve_dead_crit` 同 scope 周期性复发且对应单元
`systemctl is-enabled`=not-found/disabled 在 unit_registry 期望
内——先对拍两册再查单元本身。unit_registry 说「有意退役」+
nerve_registry 说「crit 在册等搏」=漂移实锤，非单元病。

**修法**：退役单元的 nerve_registry 行 `beat_src→"none"`
（vital=na 剔出死判）+`desc` 钉「退役——继任活性链=X」——
保在册透明不删行（fin_0344「剔出判据保在册透明」先例；
若复活改回 beat_src 一字段即复）。`freeze_gate` 救不了本坑：
它豁免「冻结期合法静默」，不豁免「结构性不存在」。
UPDATE 用 `jsonb_array_elements(...) WITH ORDINALITY` 按 `id`
定位改单字段——不整组重写防全数组抄写漂移。

**推广**：凡「登记册 A 说退役、登记册 B 还在等它干活」——
判据面（census/差分/阈值）消费的是哪册就修哪册，且修时
三册同窗对齐。wakebus 路由表踹已删单元=fail-open 日志噪音
（kick 败不自激，timer 兜底语义已随退役失效——在案不修，
踹败行即「该路由已死」的免费探针）。
