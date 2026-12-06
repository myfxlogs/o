---
schema_version: 2
id: runtime-outside-vc-blackbox-edit
kind: pitfall
risk: high
status: verified
keywords: [版本控制外, 黑箱改, 运行位, pipewatch, 监视者无人监视, 单向正本, symlink]
scope: [部署, 监控面, /opt/o-research/bin, resident_units]
summary: 常驻运行位件不在任何 git 仓=黑箱改无征兆——无史无回滚无复审，坏编辑=监控盲死（监视者无人监视的递归洞）。O-70100 实案：pipewatch.py 在 /opt/o-research/bin 原地被两 agent 一夜迭改。正解=仓内正本+部署 reconcile 单向拷贝运行 artifact；symlink 直读仓曾被否——黑箱经 symlink 会脏 /opt/o 部署树而非被覆盖。
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: ticket
    ref: O-70100（prompts/O-70100-pipewatch-versioning.md——bug 行「12-06一夜两agent原地黑箱改」）
  - type: code
    ref: tools/pipewatch/pipewatch.py（首 commit=运行位 sha1 13115c2a7131316c3ad9676fff5562f7bf6beeb0 历史抢救）
  - type: code
    ref: deploy/o-pipewatch.service（gen 常驻环入册 resident_units oci单元）
  - type: code
    ref: scripts/pipewatch_reconcile.sh（仓内正本→运行artifact单向拷贝闭路）
---

# 运行位件版本控制外=黑箱改无征兆——监视者无人监视的递归洞

## 坑形

`/opt/o-research/bin/` 类运行位目录不在任何 git 仓管辖——
文件可被任意会话原地编辑：无 commit 史（改坏无法 diff 回滚）、
无复审径（改动不经 check_all/绿戳）、无版本对拍（运行件与
「应该是什么」无从核证）。对**监控面自身**此坑递归放大：
监视者坏了没人发现——pipewatch.py 12-06 一夜两 agent 迭改，
若改出错=工厂层主监控盲死且无任何告警面能报它自己死了
（帧龄自知死 O-70040 补的正是此洞的观测侧，根子在版本控制外）。

## 正解（O-70100 落地形态）

- **单向正本**：码面入仓（`tools/pipewatch/pipewatch.py`），
  运行位 `/opt/o-research/bin/pipewatch.py` 只是部署 artifact，
  由 `scripts/pipewatch_reconcile.sh` 单向拷贝收敛——禁双正本并存。
- **部署=reconcile**：deploy_watch tree-sync 后调用 reconcile；
  runtime/unit 漂移才修，稳态幂等零刷屏。gen 常驻归 systemd，
  show 归 tmux/watchdog，避免双源竞写状态文件。
- **黑箱改物理封闭**：黑箱改运行 artifact 不脏 `/opt/o` 部署树，
  下一拍 reconcile 直接覆回。symlink 直读仓方案已被否：它会把
  黑箱编辑传导成 `/opt/o` 部署树脏面，不是真正封闭。
- **常驻件入册**：gen 环立 `deploy/o-pipewatch.service`
  （Type=simple Restart=always）+ `docs/resident_units.txt`
  登记——check_resident_units 对拍闸在案，新常驻监控面
  从此必经登记卡口。

## 残余面（同坑未收编——后续票候选）

`/opt/o-research/bin/` pipewatch 族黑箱面已清零：pipeup.sh/
pipewatchdog.sh 由 O-70160 收编为仓内正本 shim+reconcile 单向拷贝
artifact；pipewatch.sh（v1 bash 死件,零调用面）已删（2026-12-06
ops_event #75110）；testrun.sh（testdb租约人工正式件）由 O-70170
收编 scripts/testrun.sh,运行位删除,调用面=仓内径。
