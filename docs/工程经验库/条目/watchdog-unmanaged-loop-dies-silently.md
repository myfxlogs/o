---
schema_version: 2
id: watchdog-unmanaged-loop-dies-silently
kind: pitfall
risk: high
status: verified
keywords: [watchdog, 监控者失监, unmanaged loop, systemd timer, oneshot, pipewatchdog]
scope: [pipewatch, pipewatchdog, systemd, reconcile, 监控面]
summary: 'watchdog 若实现为版本控制外、无 supervisor 的常驻 shell loop，它自己就是无声单点：进程死后无人拉起，日志只是停止，被监控面看似仍有人守。正形不是再写一个 watcher-of-watcher，而是 systemd timer 唤 oneshot reconcile（每拍取当前仓码）或 systemd service Restart=always，并把 unit 安装/enable纳入同一 reconcile 闭路。'
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: runtime
    ref: '2026-12-06 /opt/o-research/bin/pipewatchdog.sh 无进程，/tmp/pipewatchdog.log 末行当10-26 10:26:45，pipewatch show/gen 实仍在跑'
  - type: code
    ref: scripts/pipewatch_reconcile.sh
---

# watchdog 无 supervisor=监控者自身无声死亡

## 坑形

「看守者」若只是一个手工拉起的常驻 shell loop：

- 不在版本控制内，改动无审查/无部署闭路；
- 不由 systemd/timer 管理，死后无人拉起；
- 它监控的对象可能仍健康，于是没有表面故障提醒人去看看守者；
- 日志停止本身就是唯一信号，但通常没有人主动读。

这构成递归洞：watchdog 用来看护系统，却没有同等级看护自己。

## 实案

2026-12-06 取证 `/opt/o-research/bin/pipewatchdog.sh`：

- 版本控制外黑箱件；
- `ps` 无 `pipewatchdog` 进程；
- `/tmp/pipewatchdog.log` 末行停在 `12-06 10:26:45`；
- 当时 pipewatch gen/show 仍在跑，所以 watchdog 死亡没有外在噪声。

## 正解

1. 不再写 watcher-of-watcher 递归。
2. watchdog 逻辑收成幂等 reconcile/oneshot。
3. 用 systemd timer 按拍唤醒；每拍从仓内当前码执行。
4. unit 文件的 copy、daemon-reload、enable/start 也必须由同一 reconcile 闭路维护。
5. 退役旧 loop 时，覆盖文件不等于清尸：已经运行中的 shell loop 仍按内存里的旧逻辑跑。须按实证 argv 精确匹配清理（本案 `pipewatchdog -c ...`），禁泛配名字误杀手工 shim/取证命令。
6. 若必须常驻，则至少 `Restart=always`；但无状态时 timer+oneshot 更优——无长期旧码尸体。

## 判读

「有 watchdog」不是闭路；只有「watchdog 的调度、安装、升级、失败可见性也被管护」才是闭路。
