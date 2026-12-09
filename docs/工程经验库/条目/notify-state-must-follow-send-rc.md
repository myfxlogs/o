---
schema_version: 2
id: notify-state-must-follow-send-rc
title: 通知态记忆必须在投递 rc 确认后落账——先记 state 后 seat_send=拒发静默吞升级
kind: pitfall
risk: high
status: verified
keywords: [seat_send, 通知去重, fingerprint, fail-closed, SEAT_NAME, TMUX, cos_scan, 状态机]
scope: [tools/opstool/cos_scan.sh, /opt/o-research/bin/seat_send.sh, 通知类守望器通用]
source: 工单O-71180 cos_scan 首跑实证——state 先写 ntf=1 后 seat_send 被 TMUX/SEAT_NAME 冲突 fail-closed 拒发，15 项 finding 全判「已报」永静默
---

# 通知态记忆必须在投递 rc 确认后落账

## 病灶（O-71180 实证）

cos_scan 首版顺序：算指纹→写 state.tsv（ntf=1）→seat_send。首跑时
seat_send 因 `TMUX源席=Devin 与 SEAT_NAME=machine 冲突` fail-closed
拒发（rc=3），但 state 已把 15 项 finding 全标「已通知」——
同指纹下拍起永判同态静默，**P0 live_drought 升件被吞**。

## 判式

凡「去重记忆 + 外发通知」双件结构：

- **state 落账必须在投递 rc 返回之后**；发送败 → 该批键
  `ntf=0 nts=0` 复位，下拍即重试（升级/新增不被吞）。
- 复位范围只限**本拍真通知的键**（nts=本拍epoch ∧ ntf=1）——
  同 sev 老已报键 nts 为旧值不动，否则一次发送败把历史全量
  打回待重报=过度通知。
- 聚合发送（P0/P1 各一条）按 sev 维度记成败——本拍 P0 败只复位
  P0 键，P1 成功键不受影响。

## 连带坑：SEAT_NAME 与 TMUX 宿主冲突

seat_send.sh fail-closed：TMUX 内运行时 src 强制=tmux 会话名，
SEAT_NAME 与其不等即拒（逃生 SEAT_SEND_ALLOW_MISMATCH=1 但会留
mismatch=1 痕）。守望器/cron 脚本投递须分径：

- **tmux 径**：`env -u SEAT_NAME bash seat_send.sh`——src 自动=宿主席
  （手动触发/会话内调试）；
- **cron/裸壳径**：`SEAT_NAME=machine`（白名单位）。

判据：`[ -n "${TMUX:-}" ]` 分支，不可无脑注 SEAT_NAME。

## 连带坑：bash 函数定义管道不执行

`collect() { ...; } | while read` —— 管道左侧是**函数定义命令**
（无 stdout），函数体不执行，while 读空。采集函数必须先定义、
再以 `while ... done < <(collect)` 或 `collect | while`（调用位）
驱动。写完必 `bash -n` + 实跑一次验证产出非空。

## 落点

- 件：`tools/opstool/cos_scan.sh`（O-71180）——send.log 留痕+
  sendfail= 计数入 done 行；桩测案⑧覆盖复位/不误伤/补发三面。
