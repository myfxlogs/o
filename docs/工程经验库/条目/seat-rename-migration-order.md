---
schema_version: 2
id: seat-rename-migration-order
title: 席位正名迁移次序——工具链先行、兜底回读保历史、tmux改名永远最后
kind: pattern
risk: medium
status: verified
keywords: [席位正名, Devin, Dev2, 迁移, seat_ticket, seat_send, tmux, 编制令]
scope: [tools/opstool/seat_send.sh, tools/opstool/seat_ticket.sh, tools/opstool/ticket_dispatch.sh, tools/opstool/*_test.sh]
source: 工单O-99387——业主令Devin席正名Dev2，opstool签字矩阵/白名单/广播/夹具与编制文档残句仍写Devin；先迁工具链否则tmux改名后签字通讯断
---

# 席位正名迁移次序

## 判式

席位改名不是文案替换，是**身份面全链迁移**。次序钉死：

1. **工具链正本先迁**（仓内 tools/opstool）：签字矩阵、非tmux
   白名单、公池广播、持票人绑定、未知席名单——旧名必须
   fail-closed 拒绝（rc=2/rc=3），不是静默兼容；
2. **兜底/回读面按原样**：rejected 兜底读 transitions.seat
   历史签字——旧名在册事实必须仍可通知到（tmux 未改名前
   dst=旧名会话仍在），机制不认席位册正名；
3. **测试夹具同步+新增拒签锚**：有效席用例换新名，旧名留
   「拒签」语义锚（不可删——正名后旧名复活=回归）；
4. **文档残句归一**：固定席集合/签字矩阵/广播口径/角色卡
   正本逐处核，角色卡旧名文件标「迁移期非正席卡」；
5. **tmux rename 永远最后**：由控制面在「无活跃旧名票」后
   执行——先改名后迁工具=签字通讯物理断链。

## 实证（O-99387）

- seat_ticket 矩阵 `Dev|Devin`→`Dev|Dev2` 三处（签字臂/
  绑定闸）+广播 `Dev Devin`→`Dev Dev2`+未知席名单；
- seat_send 白名单同换，拒因文标「Devin已正名Dev2」；
- ②兜底测试保留 Devin 历史签行——证旧签仍可回读通知；
- 编制文档 6 处残句归一，roles/Devin.md 加迁移期头标，
  Dev2.md 本已为正席卡。
