---
schema_version: 2
id: desklife-close-evidence-anchor
kind: pitfall
risk: medium
status: verified
keywords: [desklife, 交付实据销, 销案证据, 落地尖, ticketLandState, ops_event_act, 挂票过期, O-71000, 审计1206]
scope: [internal/portfolio/hunger/desklife.go, internal/portfolio/hunger/desklife_landpair.go, scripts/audit/asserts, ops_event, ops_event_act, ops_ticket_desk]
mech: [mech#名册盲]
immune_layer: [机制防呆]
summary: desklife 交付实据销案行只写泛词「尖为master/部署祖先」不载本次采纳支尖——83 张近7d自动销票结构性不可回放；修法=ticketLandState 拆 landTip 返回（字面=票面sha/祖先=簿记尖40hex），销行落地尖=<40hex>；挂票过期复验=scripts/audit/asserts/expired-suspension-revalidation.sh 常驻断言
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [票桌生命周期, 自动销案, 落地配对, 挂票复验, 审计回放]
evidence_refs:
  - type: ticket
    ref: O-71000
  - type: doc
    ref: 孤儿支 audit/1206-closure-review tip=dede8efbaded0d2427edcc7e5f82ac39c93c1841
  - type: doc
    ref: internal/portfolio/hunger/desklife_landpair.go
---

## 事实/症状

审计/1206-closure-review 复审孤儿支揪出两锚：
① `deskDeliveredSweep` 交付实据销行 note 只写
「契形回执/处置@sha 在案+尖为master/部署祖先」——不带本次
`ticketLandState` 采纳的支尖全 sha，83 张近 7d 自动销票下游审计
只能凭泛词复核=结构性不可回放（哪一尖/哪行落地账全丢）。
② 挂票（ops_event_act act='suspend'）期限耗尽后缺机器态
close/resume/续挂复验锚——生产实证 #52778 交付+落成+部署三证在案
但挂起 72h 过期未销；#26362 前提未熟挂起 168h 过期未续挂。

## 根因或策略解释

销案行是 append-only 账本里「机器判词」——判词不自带判据指纹，
事后任何复核都要重跑整套谓词（契形回执+落地祖先配对+git 祖先判），
而 git 面只在宿主在场、簿记面 30d 窗会滚动——**判词与判据时空分离
=名册盲**（判出「销」却指不出「凭什么销」）。挂票面同理：
suspend 期限字段（susp_hours/期限=h 解析）耗尽后，散文注记不恢复
机器态，票从挂起保护面跌回 workable 或把已完工交付晾在验收外。

## 处置

① `ticketLandState` 拆第三返回 `landTip`：字面配对=票面 sha
（即落地件 `尖=` 同值）；祖先配对=簿记尖——landShas 中 40hex
者优先（=采纳支尖实证），非全 sha 退票面 sha（deskNoteShas 恒
40hex 钉死）。销行 note 追加 `+落地尖=<40hex>`——`落地尖=` 前缀
`地` 字规避 deskTipKeyRe 自指纹（销行自身不成据行 sha）。
② `scripts/audit/asserts/expired-suspension-revalidation.sh`
毕业常驻：30d 工单窗内，最新 suspend 过期且无 resume/close/续挂
suspend=滞留违例。生产实证绿（669 工单/16 未销/2 挂起窗内零违例
——非空转断言）；机制面=ops_event_act 活写面（suspend/resume/
close 族当日仍在落）已覆盖复验语义，本票只补测试不重复造机制。

## 判读要点

- 机器判词行必须自载判据指纹：销/放/拒类处置行至少带一个可回放
  的 40hex 或行 id——泛词判词=审计债。
- 销案行内嵌 sha 要防自指纹：键名设计避开 deskNoteShas/
  shaRe 提取面（`落地尖=` 借 `地` 前缀隔离），否则销行本身被
  下轮扫面当据行 sha 二次消费。
- 祖先配对场景「采纳支尖」≠「票面 sha」：rebase/merge 移位后票面
  sha 是历史指纹，簿记尖才是落地账实证——landTip 取簿记尖优先。
- 审计断言毕业判据=生产非空转绿：先跑真库确认断言有输入面
  （本例 2 挂起/16 未销票在窗内）再常驻，防「绿=没数据」假锚。
