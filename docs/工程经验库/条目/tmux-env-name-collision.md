---
schema_version: 2
id: tmux-env-name-collision
kind: pitfall
risk: medium
status: verified
keywords: [tmux, TMUX环境变量, 变量撞名, 嵌套tmux, server分裂, env剥除]
scope: [脚本测试, 监控面, tmux show, 部署reconcile]
summary: '`TMUX` 是 tmux 保留环境变量，脚本禁拿它当普通命令变量；在 tmux 内手跑脚本时赋值会继承 export 属性并污染子进程，可能让 `tmux new-session` 走嵌套/异常 server 面。脚本变量改名 `TMUX_BIN`，发起 detached tmux 用 `env -u TMUX`。'
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: code
    ref: scripts/pipewatch_reconcile.sh（tmuxdo env -u TMUX）
  - type: runtime
    ref: 2026-12-06 人工reconcile后第二 tmux server/process 2308080/2308096 实证并清场
---

# `TMUX` 变量撞名——tmux 保留环境被脚本污染

## 坑形

`TMUX` 不是普通词，是 tmux 标识「当前 client 属于哪个 server/pane」的
保留环境变量。bash 中若该变量本来 exported，脚本内再赋值：

```bash
TMUX=${O_PW_TMUX:-tmux}
```

会保留 export 属性，继续传给子进程。于是 `tmux new-session` 看到的
`TMUX` 已不是真实 socket/pane 三元组，而是脚本随手写的命令名/覆盖值，
嵌套 tmux 面行为失真，甚至裂出第二 server/session。

## 实案

O-70100 reconcile 在 tmux 内人工执行后，现场出现第二个
`tmux new-session ... pipe` server/process，而原 pipe session其实仍在。
清理后确认根因就是脚本把 `TMUX` 当普通变量占用。

## 正解

- 保留环境名禁占用：脚本变量叫 `TMUX_BIN`/`TMUX_CMD`，不叫 `TMUX`。
- 发起 detached tmux 统一 `env -u TMUX tmux ...`，不继承当前 pane 身份。
- 桩测显式注入外层 `TMUX=/tmp/fake...`，并让 tmux 桩记录 `envTMUX`，
  断言子进程面为 unset——只断言「不含 tmux」证据不足。
