---
schema_version: 2
id: git-filemode-exec-bit-lost-rc126
kind: pitfall
risk: medium
status: observed
keywords: ["exec bit", "100644", "100755", "rc126", "权限拒", "git ls-files -s", "file mode", "调度直调"]
scope: [git文件mode, .sh脚本, systemd/cron调度面]
summary: .sh 入库丢执行位（git 记 100644）→调度面直调 rc=126 静默拒跑；入库核 mode+调度走 bash <script> 免位依赖；rc126=权限拒与 rc127=找不到分治。
first_seen: 2026-11-08
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: doc
    ref: docs/工程经验库/待归纳.md（staging 原档——纪元3归纲转正）
---

## 事实/症状

dm_autoapprove.sh git 记 100644 缺执行位——调度面直调 rc=126 机批闸径败，候选批准面滞留（ops_event#3566，2026-11-08；根因落行#3632）。

## 根因或策略解释

文件创建/amend 流程中执行位未保留——git 只记 mode 位，100644 入库后 `./script.sh` 直调=permission denied。手跑 `bash script.sh` 不受影响故开发期不可见，调度面直调才炸。

## 处置

- .sh 入库必保 100755——`chmod +x` 后 `git ls-files -s` 核 mode（应见 100755）
- 调度面直调脚本前 `test -x` 或走 `bash <script>` 免位依赖
- 排障分治：rc=126=权限拒（查 file mode），rc=127=找不到（查路径）
- **systemd ExecStart 直执变体**（O-100012②，2026-12-10）：
  dispatch_verdict.sh 入仓 100644→o-verdict-dispatch.service
  203/EXEC deployed-but-dark（deploy=ok 但机器从未能跑，CTO 本机
  chmod 救急仓内未修=部署树重置即复发）。ExecStart 首词直执
  目标不走 bash 前缀时执行位是硬前提——`git update-index
  --chmod=+x` 修仓内 mode。**机械闸已立**：
  `scripts/check_unit_execbit.sh`（check_all unit-execbit 步）
  对拍 deploy/**/*.service 全部 ExecStart 首词——解析进仓者
  git mode 必须 100755，解释器前缀/仓外径免判——本条目
  falsifies_when 的「入库闸拦截」对 systemd ExecStart 子集已成真。

## 证据

- check: staging 原档 ops_event#3566/#3632 实案
- result: git 记 100644→直调 rc126
- ref: 待归纳 staging 原文（本条目转正件）
- O-100012②：o-verdict-dispatch.service ExecStart 直执
  dispatch_verdict.sh（仓内 100644）→systemd 203/EXEC；
  修法=update-index --chmod=+x+check_unit_execbit.sh 对拍闸
  （6 案桩测+真仓 7 目标全绿）

## 反证条件

- falsizes_when: 仓规/钩强制 .sh 入库 mode=100755 检查（入库闸拦截）

## 适用边界

- 一切 git 跟踪的可执行脚本（scripts/、hooks/、wt 内件、镜像内脚本面）；bash 显式调用径不受影响但属侥幸非设计

## 伴生量表（T-0332）

- gauge_name: n/a
- class: 缺席
- query: n/a
- threshold: n/a（豁免：入库卫生件——判据=git ls-files -s 人工核/钩可补闸）
