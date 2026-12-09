---
schema_version: 2
id: seat-matrix-charter-drift
title: 席位权限矩阵必须随编制令同步——宪章改了工具没跟上=身份伪装缝
kind: pitfall
risk: medium
status: verified
keywords: [seat_ticket, 编制令, 权限矩阵, CTO, COS, 身份伪装, opstool]
scope: [tools/opstool/seat_ticket.sh, tools/opstool/ticket_dispatch.sh, tools/opstool/seat_send.sh, tools/opstool/ticket_nudge_watch.sh, tools/opstool/cos_scan.sh]
source: 工单O-99329——总工办编制修正案派票/废票签字归CTO，但opstool仍写死COS：dispatch仅COS、矩阵无CTO、send白名单无CTO，CTO只能冒用COS=明文禁止的身份伪装
---

# 席位权限矩阵必须随编制令同步

## 病灶

编制令（2026-12-09 CTO 接手工程运营）改了宪章层权限归属，
但 `tools/opstool/` 四个文件仍按旧编制写死：

- `ticket_dispatch.sh` 硬闸 `SEAT=COS`——CTO 走正径被拒，只能冒名；
- `seat_ticket.sh` 矩阵无 CTO 臂——CTO 签 dispatched/dropped 落
  「未知席」；
- `seat_send.sh` 非 tmux 白名单无 CTO——CTO cron/裸壳发信被拒；
- `ticket_nudge_watch.sh` dispatched 催办 `who=COS`——催错席。

后果不是「功能缺」而是**逼人违规**：唯一能用的路径=冒用 COS
身份，正是 fail-closed 设计要防的伪装。

## 判式

凡编制/宪章层权限变更（谁签什么/谁派什么/谁催什么），
**同步面=全部消费该权限的工具件**，不只是宪章文档：

1. grep 权限词的所有消费点（签字矩阵/派发闸/白名单/催办路由）；
2. 每处要么迁移要么显式标「过渡兼容」——不得留无标旧口径；
3. 催办/通知路由（who=谁）同属权限面，一并核。

## 处置（O-99329）

- dispatch 正径 COS→CTO（仅 CTO）；
- seat_ticket 矩阵 +CTO(dispatched/dropped)；COS 同权保留但注释
  标「过渡兼容——资金/方向票废票裁决仍归 COS/业主」；
- seat_send 白名单 +CTO；nudge dispatched who COS→CTO；
- 桩测三件补齐：send CTO 放行/矩阵 CTO 放行+越权拒/dispatch
  非CTO拒+CTO正径。

## 复发面（O-99610，2026-12-10）

`cos_scan.sh` deployed<24h 聚合件标题仍写「待 COS 终检 N票」——
终检权属编制令已归 CTO（工程终检）/COS（仅资金风险裁决），
通知口径未同步=同坑复发。判式「通知路由同属权限面」实证命中：
修法=triage CSV 三分类（cos_required→P0升COS / cto_final·未列→
P1归CTO / noise_closed 出队），标题改「待 CTO 分类终检」+三类
计数入快照。**grep 同步面教训**：编制令落地后应全仓扫
「COS 终检/待 COS/谁终检」类口径词，不只扫权限函数。
