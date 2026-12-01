---
schema_version: 2
id: test-stub-dest-fallback-prod-pollution
kind: pitfall
risk: high
status: verified
keywords: [test stub, rsync, T_SYNC_DEST, fallback, /opt/o, 测试污染, deploy_watch_test, fail-closed]
scope: [deployment, testing, shell fixture]
summary: 外部命令桩若把「测试目的地缺省」回退成剥 host 后的真实路径，漏注一个环境变量就会把夹具文件写进调用机真实部署树；桩的目的地必须强制显式注入，缺失=fail-closed，不得回退真实路径
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: []
evidence_refs:
  - type: doc
    ref: scripts/deploy_watch_test.sh
  - type: server_fact
    ref: "2026-12-01 /opt/o deploy_image.sh/arm_faces_lib.sh 被夹具 stub 覆盖，docs/base.md+docs/note.md 出现，已隔离 /tmp/o-deploytree-testcontam-20261201104217"
---

# 测试桩目的地回退真实路径=反向污染生产面

## 病灶

`deploy_watch_test.sh` 的 rsync 桩原取：

```bash
dst="${T_SYNC_DEST:-${dst##*:}}"
```

`T_SYNC_DEST` 一旦漏注，桩就把 rsync 目标 `root@...:/opt/o/` 剥掉 host，
写进**调用机真实 `/opt/o/`**。心跳写败案手工复制了一份精简 env，正漏
`T_SYNC_DEST`；夹具里的 stub `deploy_image.sh`、`arm_faces_lib.sh`、
`docs/base.md`、`docs/note.md` 因此被拷进部署树。测试自身 PASS=88，
污染在测试外爆雷——这是桩边界反向穿透，不是产品码行为。

## 判据

- 测试桩的外写目的地必须是**显式注入的夹具路径**；
- 注入缺失=装配败，桩必须非零 fail-closed；
- 禁止把命令原本面向生产的 host/path 剥前缀后当本地默认目的地；
- 多env入口不可复制散落——统一走同一 runner/env 面，漏一件就失隔离。

## 修法在案

- rsync 桩：`T_SYNC_DEST` 缺失即 `exit 2`，不再回退 `${dst##*:}`；
- 心跳写败案改走统一 `run_dw`，`T_HB_FAIL` 纳入 runner 显式环境面；
- 修后重跑 `bash scripts/deploy_watch_test.sh` PASS=91 FAIL=0，
  `/opt/o` git status 保持干净。
