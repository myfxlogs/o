---
schema_version: 2
id: lesson-terminal-orphan-esc-sweep
kind: pitfall
status: verified
risk: medium
source: 工单O-99900——canon_hit_zero 取证（ops_event#79072 处置席自问）：lesson 翻 verdicted/canon 后 inferloop lessonConsume 只扫 status='pending'，其 learn_canon/learn_stale scope 开态升件无机械闭环者；#68047/#68163 靠处置席手销判词「假于当前」在案
keywords: [fin_eng_lesson, learn_canon, learn_stale, inferloop, lessonConsume, 孤儿升件, 恢复行, 升件#引证, pending, verdicted, canon, 状态机闭环]
---

## 事实/症状

`lessonConsume`（cmd/core/inferloop.go）消费环的扫描面是
`fin_eng_lesson WHERE status='pending'`——lesson 一旦翻
verdicted/canon，整行退出评估面。但它名下的 learn_canon
（签名簇复火待 canon 化）与 learn_stale（pending>7d 陈尸）
升件 scope=`lesson:<signature>` 是**独立账簿**——升件行在
ops_event 里不会随 lesson 终态自动闭合。结果：底层命题已死
（lesson 已终态），升件仍挂 ops_esc_pending 开态，无人机械
收尸——生产实证 #68047/#68163 由处置席 2026-12-05 手工
「销——底层命题判词：假于当前」补闭。

同类盲区还有第二层：`escEdgeUV` 的 dead=false→recoverNote
只在 `deadSince` 内存键存在时发恢复行——o-core 重启后
内存清零，簇早已熄火的升件同样无机械闭环（24h dedup 窗外
更无再触发机会）。

## 根因

状态机缺「终态出列→关联升件账」的级联闭合边。扫描面按
「待评对象」（pending lesson）划界，而升件的存续判据是
「底层命题是否还活着」——两者在 lesson 出 pending 的瞬间
脱钩，设计上没有任何组件拥有这条边。

## 修法（O-99900 落地形）

`lessonConsume` 尾挂 `lessonEscOrphanSweep`：扫
`status<>'pending'` 且无同签名 pending 行的 lesson，其
learn_canon/learn_stale scope 存在**未销**升件（未销判据=
后文无 `升件#<id>` 引证，与 escalateUnresolved 同式不限龄）
→落 `恢复` 行引升件#id 自闭。只闭升件账，**不动 lesson
终态**——「底层命题已出 pending」是机械事实可机械闭；
「教训判词对不对」仍归会话，spec④ 边界钉死。

## 判式（防再犯）

- **凡「对象有生命周期+衍生账簿」结构**：终态迁移必须显式
  枚举衍生账簿的闭合动作，或由独立 sweep 周期对账——
  「扫描面只含活跃态」≠「衍生物自动消亡」。
- **内存边沿（deadSince 类）不是持久状态机**：重启即失忆，
  依赖内存沿触发的恢复动作必须有 DB 侧对账兜底。
- 孤儿 sweep 的幂等锚=恢复行自身即引证（NOT EXISTS 判据
  下拍自动转已销），无需额外去重键。

## 锚

- 码：`cmd/core/inferloop.go` `lessonEscOrphanSweep`；
  测试 `TestLessonEscOrphanSweep`（pending+verdicted 同签名
  并存不闭/pending→verdicted→自闭/复拍幂等三锚）。
- 账：ops_event #79072（自问立案）、#68047/#68163（手销先例）、
  fin_0129 `ops_decision_lesson_verdict`（判词触发器——UPDATE
  status='verdicted' 必须同带 verdict_ref 否则 ops_decision
  check 拒）。
