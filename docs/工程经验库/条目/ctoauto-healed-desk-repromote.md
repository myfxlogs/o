---
schema_version: 2
id: ctoauto-healed-desk-repromote
kind: pitfall
risk: medium
status: verified
keywords: [cto_auto, desk, intake, 重复升件, 已愈病灶, closed=f, promoted, O-99630, O-99640, 陈旧病历]
scope: [ops_ticket_desk, ops_cto_intake, 工单/desk-生命周期, cto_auto分诊]
mech: [mech#名册盲]
immune_layer: [机制防呆]
summary: desk 工单在纪元3收口链成形前完工者 closed=f 永不闭合——cto_auto desk lane 把已愈病灶反复 promote 成新施工票（O-99630←desk:81072/O-70560、O-99640←desk:81410/O-70990 两案实证，#98028 孤儿对同批在途）；审计径=先查 desk↔O票映射与原施工 commit，病灶已愈则出审计裁定文档不施工，desk 销账权属归 CTO/Land 非施工席
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [cto_auto分诊, desk病历闭合, 审计裁定, 重复升件甄别]
evidence_refs:
  - type: ticket
    ref: O-99630
  - type: ticket
    ref: O-99640
  - type: doc
    ref: docs/O-99630-pipe-mv-audit-2026-12-09.md
  - type: doc
    ref: docs/O-99640-earn-digest-restart-audit-2026-12-09.md
---

# cto_auto 对已愈 desk 病历重复升件——审计先行甄别径

## 现象

`ops_cto_intake` desk lane（dedupe_key=`desk:<id>`）对 `ops_ticket_desk`
closed=f 的工单持续上浮，cto_auto 批分诊 promote 成新 O 票——但病灶
本体可能早已由前置 O 票根修+部署+生产实证健康。施工席若按 spec
「根修」字面动工=对已愈病灶重复施工。

## 两案实证（2026-12-09 同批 promoted）

| intake | desk | 原施工票 | 根修 commit | 审计裁定 |
|---|---|---|---|---|
| desk:81072 | 81072 pipe投影物化 | O-70560 | `7a1f57548`（fin_0362+刷新器+诚实失效） | O-99630=重复件不施工 |
| desk:81410 | 81410 earn digest重启窗 | O-70990 | `9d58b1804`（checkpoint+SIGTERM冲刷+boot短窗） | O-99640=重复件不施工 |
| desk:98028 | config:evidence→∅孤儿对 | O-99620 | `48f74e998`（depConfigReaders补登） | 部署后自闭，勿再升件 |

## 审计甄别径（接票先走此序，勿直施工）

1. **映射考古**：desk id → ticket_no/原 O 票 → `git log --grep` 找根修
   commit → `git merge-base --is-ancestor <commit> origin/master` 证在产。
2. **生产实证**：按 desk note 验收锚逐条查 PG/SG 实测（参照
   O-99630/O-99640 两份审计文档表格形态）。
3. **已愈→审计裁定文档收口**：`docs/O-<票>-<名>-audit-<日期>.md` 载
   证据链+生产实测+裁定，不动码面；check_all docs-only 绿戳收口。
4. **desk 销账非施工席权**：closed=f 的 desk 行关闭需「施工收口/落地/
   结案」act 或 CTO 分诊 consumed——施工席不代笔，裁定文档留档移交
   CTO/Land，否则 cto_auto 继续重复升件（本坑=生成面缺陷非个案）。

## 反向警戒

- **勿见 closed=f 即判重复**：desk 行未闭合≠病灶未修——必须先证
  原施工 commit 在 master+部署+生产锚绿，三缺一不可下「已愈」结论。
- **勿把审计裁定当逃工**：spec 明令「先审计再施工」——审计出「需施工」
  结论时照常施工，裁定文档只在「已愈」分支适用。
