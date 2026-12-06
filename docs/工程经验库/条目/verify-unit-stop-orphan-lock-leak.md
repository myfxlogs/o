---
schema_version: 2
id: verify-unit-stop-orphan-lock-leak
kind: pitfall
risk: high
status: verified
keywords: [systemd, cgroup, KillMode, transient unit, systemd-run, scope, flock, OFD, check_all, testdb 租约, 锁泄漏, 孤儿进程, setsid, nohup, 双fork, o-land-queue, o-manual-check]
scope: [scripts/check_all.sh, scripts/verify_guard.sh, scripts/testdb_lease.sh, scripts/checktest_slot.sh, scripts/testrun.sh, scripts/land_queue.sh, systemd --user transient units]
summary: systemd stop 杀 cgroup 树实证成立（setsid/nohup/双fork 不脱 cgroup）；真残留+持锁根=systemd-run --scope/--pipe 型 fd 继承逃逸件与非 systemd 径无兜底——根修=TERM trap 后代树自净+子件验证锁 fd 全关域（verify_exec/闸段关域子壳）
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: [生产取证]
evidence_refs:
  - type: doc
    ref: scripts/verify_guard.sh
  - type: doc
    ref: scripts/verify_guard_test.sh
  - type: doc
    ref: scripts/check_all.sh
---

## 事实/症状

2026-12-06 o-land-queue.service stop 后其机器链 check_all/go test
进程树仍存活需人工清场（ops_event#74749 交接锚）；同日下午
stop o-manual-check-70160 未验子树死透（侥幸零残留，机制未修）。
表面问=「transient unit stop 后子进程树可残留存活+持锁 fd 泄漏」。

## 根因或策略解释

取证分层（verify_guard_test.sh 桩证+journal 实证，非理论推断）：

- **cgroup 杀树成立**：systemd --user transient unit stop=
  KillMode=control-group——unit cgroup 内全部进程（主/后台/
  命令替换孙代/setsid/nohup/双fork）同灭 ~1-2s。setsid/nohup/
  双fork 改会话语义**不改 cgroup 成员**——「setsid 逃逸 cgroup」
  是伪命题，禁 setsid 径=修错靶。
- **真逃逸径=systemd-run --scope/--pipe**：子进程被移入**兄弟
  scope cgroup**——脱离被停 unit 的 cgroup 杀树**且继承父壳打开
  的全部 fd**。持 fd8 testdb 租约/fd9 树锁的逃逸件=unit 死后锁
  仍被持→后续验证全堵的泄漏根（桩测 VGBD 对照组实证：存活+
  持 fd8+flock -n 被拒）。本链现无此调用形，防再发靠 fd 关域。
- **detached sibling unit（--unit= service 形）系 manager 直生**：
  deploypipe 的 o-dpcheck-* 与手工 o-manual-check-* 是独立 unit
  非子树——停 spawner 不级联，枚举面归值守席运行律（12:59 事故
  o-dpcheck-2adc127e4b51 险漏实证）。
- **非 systemd 径无兜底**：手工/tmux/ssh 直跑 check_all 无 cgroup
  ——壳亡子树孤儿化持锁 fd=租约/槽/树锁假泄漏。
- **租约自还语义**：flock OFD 在**全部继承进程死**才释——子件
  继承 fd8 是常态（go test 显式关域是例外），泄漏面=有幸存者才
  成立；fd 关域使「幸存不持锁」结构性成立，泄漏面收窄为 CPU/端口。

## 处置

根修两件（scripts/verify_guard.sh source 件）：

1. `verify_install_term_trap`：TERM/INT/HUP→pgrep -P fixpoint 收
   本壳全部后代→TERM→1s 复扫→KILL 兜底→按 128+sig 退。只收后代
   不碰父兄弟——systemd/手工两径同安全；EXIT 陷阱（量表）照常走。
2. `verify_exec`：fd6..15 验证锁全关域唤起子件——孤儿/逃逸件
   结构性零锁 fd。check_all 闸段（build→funnel-census 20 闸）
   整体落 `exec 6>&-...` 关域子壳（BRIDGE_DEFERRED 前置赋值保
   父壳态）；散点（MODE git/docker ps/psql×2/go test+tee/
   script-light 桩谱/脏树检）逐件 verify_exec；testrun.sh 同
   接线；land_queue.sh 三处 bash -c 子件补 9>&- 队列锁不传；
   checktest_slot.sh source 期 psql 同谱关域。

## 证据

- check: `bash scripts/verify_guard_test.sh`
- result: PASS=20 FAIL=0——unit stop 后 cgroup 内子树零残留；
  VGES(verify_exec scope) 存活零锁fd / VGBD(裸 scope) 存活持
  fd8 对照在案；全灭后 flock -n 重夺=归还路径实证；非 systemd
  TERM 径后代树零残留+rc=143+锁可重夺。
- ref: scripts/verify_guard.sh 头注（取证底座全文）+工单 O-70180
  +ops_event#74749。

## 反证条件

- check: systemd --user stop 任一 transient unit 后 `pgrep -f`
  其子树标记件仍存活且非 --scope/--pipe 形逃逸
- falsifies_when: 出现 cgroup 内进程在 unit stop 后存活的实证
  （则 control-group 语义假设被推翻，根修需重审）

## 适用边界

- 双fork reparent=1 的真孤儿结构性出 pgrep -P 枚举域——TERM trap
  如实不收（systemd cgroup kill 兜底；非 systemd 径此形残留
  窗口如实接受，锁 fd 已由 verify_exec 关域结构性不持）。
- 瞬时本地 coreutils（sed/awk/grep/date/mv 级）不逐件 verify_exec
  ——孤儿窗 ms 级可接受（verify_guard.sh 头注边界声明）。
- scope 逃逸件存活与否=trap/cgroup 收编时序竞态——活件零持锁+
  全灭锁可夺为不变量断言，死活本身不作判据。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：验证基建自净件非钱径/探测面——无对应 gauges.tsv 谱系；
  运行实证面=verify_guard_test.sh 桩测（check_all script-light
  档随 verify_guard.sh 变更自动跑 *_test.sh 配套谱）。
