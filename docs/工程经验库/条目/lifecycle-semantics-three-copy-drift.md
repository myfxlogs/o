---
schema_version: 2
id: lifecycle-semantics-three-copy-drift
kind: pitfall
risk: high
status: verified
keywords: [生命周期语义, 三副本漂移, SQL投影, pipewatch, land_queue, 渲染层重算, 单源化]
scope: [tools/pipewatch, scripts/land_queue.sh, migrations, ops_event]
summary: 票生命周期语义曾存三份独立实现（ops_ticket_desk投影/landq结案判/pipewatch渲染阶梯）持续漂移——尸行「复审过20h」假相/待领数失真/死票无死因；根修=语义全下沉SQL投影单源，渲染层只搬运列零判据
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: ticket
    ref: O-70490
  - type: migration
    ref: fin_0357_pipe_lifecycle
---

## 事实/症状

- pipe 视窗三处独立重算同一生命周期语义：①`ops_ticket_desk` SQL
  投影正本；②`land_queue.sh landed_closed()` git 祖先∥票号考古结案判；
  ③`pipewatch.py` Python 侧台账阶梯+`landed_sha_ancestor` 镜像+desk
  可拣计数（只读 workable/claimed 从不读 dispatchable）。
- 实证漂移面：尸行三侠客 60940/70280/70310——rebase 落地令交付 sha
  永不入 master，Python 镜像祖先判物理闭不了→屏显「复审过 20h56m」
  假在管（O-70460 案）；待领数按 workable 计=把不可派票算进可拣；
  死票（不可派）在屏上无死因分解。

## 根因

同一语义「票在什么相位/能不能派/死因是什么」有三个实现点，各自按
自己的数据面重算：SQL 看 ops_event_act 链、landq 看 git 祖先、
Python 看台账事件+git——三者输入面不同步（rebase、票号≠行id、
O-NEXT 占位票），漂移是必然非意外。渲染层「顺手重算」=第三副本诞生。

## 处置（O-70490）

- `fin_ticket_lifecycle` 新视图=票本位生命周期投影单源：键序
  ticket_no列→note内首个O-N→行id（覆盖 O-NEXT 占位票 63350 与旧代
  O号=行id 两代形）；信号=ops_event_act 链+生命周期事件流；
  landed 后仅 act 源信号可复活新周期（尸票不再借旧事件复活）。
  输出 16 列：stage/stage_detail/closed/claimed/workable/rulable/
  dispatchable/susp_active/tier/各 epoch/sig_epoch/block_cause。
- `ops_ticket_desk` 尾列 +mech_ok 透出 dispatchable 判据件。
- pipewatch `lifecycle()` 一函数 SELECT 全列、`render()`/`negblock()`
  纯消费零判据：待领数=`dispatchable IS TRUE` 真集对拍；死票分行
  载 `block_cause`；终态（closed/landed/支尖已并）计数即销。
  物理直测面（verify worktree/git 祖先/戳）保留=事实层非语义层。
- `land_queue.sh landed_closed()` 判成即写「落地/结案」簿记行
  （14d 同支去重）——判据在 git 侧不可下沉 SQL，写侧半边同源化。

## 律

- **同一语义只允许一个判定点**：派生列进 SQL 投影，消费端只读列；
  「渲染层需要个数/相位」的冲动=去投影加列，不是去 Python 重算。
- 判据物理上无法下沉 SQL 时（git 祖先判），消费端不得镜像重算——
  改为判定点落账（写簿记行），投影从账消费。
- 票号≠行 id 是常态（70260 代起 O 号自取序列）：一切跨面引用
  必须经投影键归一，禁直取 note/ticket 裸号当 rel。
- 桩测契约：投影翻态→屏面同拍反映、零第二处码须改——验收即
  「只改 SQL 投影输入，渲染自动对」。

## 证据

migrations/fin_0357_pipe_lifecycle.sql、tools/pipewatch/pipewatch.py
（lifecycle()/render()/negblock()）、scripts/land_queue.sh
（landed_closed 结案落账段）、tools/pipewatch/pipewatch_lifecycle_test.py
（7 桩全绿）、真库对拍：70280/70310 stage=landed、60940=closed、
70350-70400 全 closed、70460=receipt、70490=doing。
