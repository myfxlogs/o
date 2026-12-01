---
schema_version: 2
id: desk-machine-read-key-notbefore
kind: pitfall
risk: medium
status: verified
keywords: [not-before, 时间锁, dispatchable, 机读键, 补载, 字典序, cast, ops_ticket_desk]
scope: [cognition, tooling]
summary: 桌面视图机读键设计三判——①append-only面补载键=rel绑行注键不改原文(时序即优先级后写赢)；②日期类键比较用字典序不用cast(畸形合法形日期一行错票瘫全视图=三面全瘫,字典序=滞留显形面不瘫)；③机读键只认字形不辨语境,spec引用示例键真实激活(写全角/拆字避之)
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: []
---

# desk-machine-read-key-notbefore —— 桌面视图机读键设计三判（not-before 案）

工单#52386/fin_0298 根修录。ops_ticket_desk 视图加时间锁语义时落定
的三个可复用判据：

## ① 补载径=rel 绑行注键，不改原文

ops_event append-only——票 note 立案后不可改。需事后补载机读键时
（#35486 补 not-before=2026-12-04 实证），**禁 UPDATE 原文**；正径=
该票的 rel 绑行（处置/在办等）note 载键，视图 LATERAL 取最新绑行键
优先、缺回退票自载键。时序即优先级——后写赢，无需显式版本。

## ② 日期类键比较用字典序，不用 ::date cast

定宽零垫 YYYY-MM-DD 字典序=时序（regex `[0-9]{4}-[0-9]{2}-[0-9]{2}`
已锁形）。cast 径遇畸形合法形日期（2026-13-45）**全视图查询报错=
拾桌/哨/桌面三面全瘫**；字典序遇畸形=该票滞留 backlog 显形（bl 计数
可观测）而面不瘫。视图谓词里禁裸 cast 任何票载文本——票 note 是
自由文本面，一行错票不能拖死全桌。

## ③ 机读键文化：note 载键即生效，spec 引用键面慎写

证=/级=P/期限=/not-before= 同族——视图只认字形不辨语境。spec 文档或
他票引用键例（「not-before=2026-12-04」作示例）在该票上**真实激活**
语义。#52386 自载示例键实证：票销出 workable 前它被自锁——无实际
伤害但形噪。引用示例键时写全角/拆字/加引述符避真激活，或接受激活
语义符票意。

**触发词**:not-before 时间锁 dispatchable 机读键 补载 字典序 cast
