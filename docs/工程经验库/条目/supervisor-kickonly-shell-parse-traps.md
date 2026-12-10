---
schema_version: 2
id: supervisor-kickonly-shell-parse-traps
kind: pitfall
risk: medium
status: verified
keywords: [supervisor, 判定件, 踹不判, psql分隔符, awk混型比较, 冷却, fail-closed]
scope: [tools/opstool/cto_supervisor.sh, tools/opstool/cto_supervisor_test.sh, tools/opstool/cos_scan.sh, tools/wakebus/batch.go]
summary: 控制面 supervisor 钦定形态=踹侧只踹判定件自判（防扫描器散踹tmux）；落地连踩两 shell 坑——psql -qAt 默认 | 分隔与 IFS=tab 解析错位致冷却静默失效、awk $1>t 对非数字串字段做字符串比较致「100|>1000」假真
---

## 形态 canon（O-99770 CTO supervisor/goal re-arm）

多源触发的控制面唤起**不要让每个扫描器各自判+各自踹 tmux**——
钦定形态：wakebus 路由事件/cos_scan 拍尾只 `systemctl start`
判定单元，触发面/空闲闸/冷却/预算/指纹全收口单一判定件
（`tools/opstool/cto_supervisor.sh`）。踹=幂等空拍无害，判=
单点可审。判定件自身三闸：忙态只更新快照（钦定「active goal
只更新快照」）、同 root 冷却、预算尽 fail-closed+跳账落账。

## 坑① psql -qAt 分隔符与 IFS 错位（冷却静默永不命中）

`psql -qAt` 默认字段分隔符是 **`|`** 不是 tab——`IFS=$'\t' read`
解析前必须显式 `-F $'\t'`。缺 `-F` 时整行 `epoch|note` 落进
`_ets` 一格，`_enote` 恒空 → roots= 回读永远取不到 →
**冷却/去重类回读闸静默失效且零报错**（桩测全绿、产线失效）。
同查询族内 `-F` 有无必须逐条核——`_cto` 查询带了 `-F $'\t'`，
`_recent` 冷却查询漏带，同文件内不一致最易漏。

## 坑② awk 字符串/数值混型比较（「100|」>「1000」为真）

awk 比较规则：两操作数非纯数值串时走**字符串比较**——
`$1='100|'`（夹带分隔符残迹）vs `t='1000'`：逐字符 '|'(0x7C)>'0'(0x30)
→ 判「100| 在通知后」=假阳性销案。凡 SQL 输出经 `|`/`:` 等
非数字串污染的字段做 `>`/`<` 数值判，**必须 `$1+0`/`t+0` 显式
数值化**。桩件夹具若手写 `100|\t...` 会把此坑喂成「测试通过
实现错误」——夹具字段分隔必须与 `-F` 实参逐字一致。

## 判读律

- 写「回读自家落账行」的闸前，先核 SELECT 输出分隔符与
  read/awk 的分隔假设同源——分隔符是隐式契约，注释不载。
- awk 数值比较前对字段 `+0` 归一；grep -o 提取的键值进
  case/比较前确认无残留分隔符。
- 「踹不判」分层的验收桩：踹件断言（kick log 有行）与判定
  断言（supervisor 各闸）分测——两层缝各自可桩，混测会把
  判定失败误读成踹失。
