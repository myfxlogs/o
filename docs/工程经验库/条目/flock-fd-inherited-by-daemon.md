---
schema_version: 2
id: flock-fd-inherited-by-daemon
kind: pitfall
risk: high
status: verified
keywords: [flock, fd继承, daemon, tmux, systemd, 锁忙, close-on-exec]
scope: [shell, systemd, tmux, reconcile, pipewatch]
summary: 'shell 以 exec 9>lock+flock 持锁后，若启动会 daemonize/常驻的子进程（tmux new-session 首 server、daemon 等），子进程可继承 fd9；脚本退出后锁仍被常驻进程持有，后续所有拍永久锁忙。正解=启动该类子进程时显式关锁 fd（如 9>&-），并用独立 socket/服务实证。'
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: runtime
    ref: '2026-12-06 独立tmux socket实证：未关fd9时 /proc/<tmux>/fd/9→锁件且脚本退出后 flock LOCK_HELD；加9>&-后 LOCK_FREE'
  - type: code
    ref: scripts/pipewatch_reconcile.sh
---

# flock fd 被 daemon 继承=锁永久占用

## 坑形

常见 shell 锁：

```bash
exec 9>"$LOCK"
flock -w 20 9
```

fd 默认随子进程继承。大多数短生命周期子进程无碍，但如果某个子进程会 daemonize 或变成长驻 server，它可能继续拿着 fd9。脚本退出后，锁文件仍因这个继承 fd 处于 locked 状态，后续拍全部「锁忙让位」，系统看似幂等实则永远不再 reconcile。

## 实证

2026-12-06 独立 tmux socket 实探：

- 未关 fd9：`tmux new-session` 后 `/proc/<tmux-server>/fd/9 -> lock`，脚本退出后 `flock` 返回 `LOCK_HELD`；
- 改 `tmux ... 9>&-`：同样流程返回 `LOCK_FREE`。

## 正解

- 对会 daemonize/常驻的子进程显式关闭锁 fd：`cmd ... 9>&-`；
- 不只测「锁能拿」，还要测「脚本退出后锁能释放」；
- 若机器已有长驻 server，测试会掩盖首 server 继承问题——须用独立 socket/洁净环境实证。
