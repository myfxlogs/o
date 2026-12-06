---
schema_version: 2
id: tmux-pane-start-command-shell-quoted
kind: pitfall
risk: medium
status: verified
keywords: [tmux, pane_start_command, shell quoted, respawn-pane, show命令漂移]
scope: [tmux, pipewatch, reconcile]
summary: 'tmux #{pane_start_command} 对含空格命令返回 shell 引号形（如 "sleep 60"），不是原始 argv 字符串；拿它和未加引号的期望命令直比会恒不等，把正确 pane 误判漂移并每分钟 respawn。机读比较前必须剥外层引号或用规范化函数。'
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: runtime
    ref: '2026-12-06 临时tmux实证：new-session sleep 60 后 pane_start_command="sleep 60"；respawn sleep 61 后="sleep 61"'
  - type: code
    ref: scripts/pipewatch_reconcile.sh
---

# tmux pane_start_command 是 shell 引号形

## 坑形

`tmux list-panes -F '#{pane_start_command}'` 对含空格命令会返回带外层双引号的 shell 表示，例如：

```text
"sleep 60"
```

不是：

```text
sleep 60
```

如果 reconcile/监控脚本直接拿它同 `sleep 60` 比较，会把正确命令误判为漂移；若继而自动 respawn，就形成每分钟重启展示面的自伤 loop。

## 正解

- 比较前剥外层单/双引号；
- 或统一把两边规范化后再比；
- 用临时 tmux session 实证，不凭 man/注释猜字面形。

## 实案

2026-12-06 `O-70160` 施工中临时 tmux 实证：`sleep 60` 的 `pane_start_command` 是 `"sleep 60"`，`respawn-pane` 后为 `"sleep 61"`。pipewatch reconcile 因实证拦截，未把误 respawn loop 带进验证。
