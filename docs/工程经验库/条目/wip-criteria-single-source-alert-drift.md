---
schema_version: 2
id: wip-criteria-single-source-alert-drift
kind: pitfall
status: verified
keywords: [WIP, ticket_nudge_watch, cos_scan, dispatched, 告警假阳性, 判据漂移, 单源, ticket_wip]
risk: medium
---

# 告警面共用判据须单源——WIP 语义双哨漂移实证（O-99990）

## 案情

cos_scan.sh 的 `dispatched` 超时报警（age≥3600s→P1→CTO）与
ticket_nudge_watch.sh 的 WIP 责任链（O-99750 根修后语义）各自实现
公池票判据。2026-12-10 05:15 实证：Dev building O-99980、Dev2
building O-99940 双席满 WIP 时，公池票 O-99950/O-99960（assignee 空）
被 cos_scan 报「dispatched 超时未接」——按 nudge 语义这是
WIP-blocked 非欠债，结构性假阳性。

## 判据（钉死口径）

- 在建占用 = `state IN ('accepted','building')` 并集（accepted/
  building 双签间瞬态也计，防超派）
- 席册 = `O_POOL_SEATS`（缺省 `Dev Dev2`）；帽 = `O_POOL_WIP_MAX`
  （缺省 1）
- 公池票（assignee 空）：任一席有空位才可按超时报警；双席满 WIP
  =WIP-blocked 只进快照计数不 emit finding
- 指定席票：席在册且在建占用≥帽=排队不报警；席闲=照常超时归责
- 空席在册仍无人领≥6h（nudge DISP_CTO_THR 同阈）=疑无法领面，
  升 CTO 裁派单质量（cos_scan 侧=独立 key `pool_unclaimed`）

## 修法

抽 `tools/opstool/ticket_wip.sh` 判据单源（pool_free_seats /
seat_wip_count / is_pool_seat / seat_wip_full 四函数），
cos_scan 与 ticket_nudge_watch 共 source——**禁止第三套漂移实现**。
nudge 外部契约 `O_NUDGE_POOL/O_NUDGE_WIP_MAX` 映射保留。

## 坑点

- **lib 缺席必须 fail-open 退旧径**：若 source 失败后函数未定义，
  `$(pool_free_seats)` 空输出会被 `[ -z ]` 判成「双席满 WIP」→
  全部公池 dispatched 永久静默=告警哑火（O-99600 stderr 吞
  finding 同型教训）。cos_scan 用 `declare -F` 三函数齐验
  `_WIPOK` 闸，缺席=走无 WIP 闸旧径（宁可误报不哑火）。
- WIP-blocked **不产生 findings key**——只进快照（wipblk_pool/
  wipblk_seat 计数+清单段），不进 state.tsv/fingerprint——
  否则 resolved 逻辑会把它当已报键误报「已恢复」。
- 多脚本共用件注意部署面：opstool_reconcile 按 `tools/opstool/*.sh`
  全量拷 `/opt/o-research/bin`——新 lib 自动同步，但**被 source 的
  件不是可独立跑件**，bash -n 语法闸兼容即可。

## 验收锚

cos_scan_test 案12-14：双席满 WIP 公池 61m 不 emit+快照计数；
一席空闲仍 emit+7h 拨龄出 pool_unclaimed；指定席满编排队不 emit、
席空后 emit。nudge_watch_test 15/15 回归绿。
