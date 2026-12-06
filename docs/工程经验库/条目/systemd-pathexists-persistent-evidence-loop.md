---
schema_version: 2
id: systemd-pathexists-persistent-evidence-loop
kind: pitfall
risk: high
status: verified
keywords: [systemd path, PathExistsGlob, 持久证据文件, 事件触发, Busy loop, mirror_push]
scope: [o-green-stamp.path, mirror_push, deploy_watch, check-green]
summary: 'systemd PathExistsGlob 盯「持续存在」的证据文件会把事件源错成状态源：几千个历史绿戳恒真，mirror_push 完成即再触发，ExecStartPost 又连锁 deploy_watch，形成 10 秒级 busy loop。持久证据只能被消费判读，事件触发要另写单 trigger 文件并用 PathChanged/PathModified。'
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: code
    ref: deploy/o-green-stamp.path
  - type: runtime
    ref: 2026-12-06 /opt/o/.git 4487个check-green戳, o-mirror-push/o-deploy-watch 10s级连环启动实证
---

# PathExistsGlob 盯持久证据=事件源错成状态源

## 坑形

`check-green-<sha>` 是 pre-push/mirror_push 要长期保留的证据文件，
不是一次性事件队列。用 `PathExistsGlob` 盯它时，只要任一历史戳存在，
path 条件恒真；service 跑完退出后立即再次触发，形成 busy loop。

## 实案

2026-12-06 `/opt/o/.git` 4487 个绿戳，`o-mirror-push` 10 秒级反复启动，
`ExecStartPost` 又连锁拉起 `o-deploy-watch`，CI 查询/reconcile/日志噪声全被放大。

## 正解

- 证据文件继续保留，不作为 Exists 触发面。
- check_all 落戳后改写单一 `check-green-trigger`。
- path 用 `PathChanged`/`PathModified` 盯 trigger。
- service 内仍保留戳龄/HEAD包含/ff 等消费判据，触发层不做业务裁决。
