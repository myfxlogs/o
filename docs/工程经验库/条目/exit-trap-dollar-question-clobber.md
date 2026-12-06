---
id: exit-trap-dollar-question-clobber
title: EXIT 陷阱里先判后取 $?——判词把出口码清零，rc 字段静默失真
kind: pit
date: 2026-12-08
source: O-70110 check_all 车间量表件（_checkall_gauge 自审抓出——未上线即修）
---

# EXIT trap $? 捕获序（check_all.sh _checkall_gauge 实证）

**坑形**：bash EXIT 陷阱函数要把「脚本出口码」记进审计行，写成

```bash
_checkall_gauge() {
  [ "${GAUGE_ARM:-0}" = "1" ] || return 0   # ← [ ] 成功把 $? 清 0
  local rc=$?                               # ← 此时 $? 已非出口码
```

`[`、`local`、任何命令都会改写 `$?`——陷阱入口的出口码必须**第一
行**捕获，先于一切判词/赋值。颠倒序=rc 字段恒 0，败跑（fail rc=1）
在账面上全绿——审计件说谎且无任何报错面。

**判别**：凡「trap 内要用 `$?`」的件，自查函数首行是否为
`local rc=$?`（或等价捕获）。`set -u` 下未设变量另需 `:-` 兜底——
陷阱径上 unbound variable 会再盖一层错。

**修法**：捕获语句置函数体首行：

```bash
_checkall_gauge() {
  local rc=$?   # 首行——EXIT 陷阱 $? = script 出口码
  [ "${GAUGE_ARM:-0}" = "1" ] || return 0
```

**推广**：同类面=ERR trap、DEBUG trap、`trap '...' EXIT` 内联串、
以及任何「先守卫后干活」的函数——守卫判词本身就是命令。
审计/量表/回执件的 rc/code/status 字段是高发区：字段错了没人会
发现，因为写入路径本身不报错。
