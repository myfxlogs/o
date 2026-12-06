---
schema_version: 2
id: pipewatch-fd1-socket-journal-blind
kind: pitfall
risk: medium
status: verified
keywords: [pipewatch, systemd-run, transient unit, journalctl, fd/1, socket, journal, 验证车间, 步进未出, cgroup, 监视面半盲, check_all]
scope: [tools/pipewatch/pipewatch.py, systemd --user transient units, scripts/check_all.sh]
summary: 监视面把 /proc/pid/fd/1 readlink 当日志文件路径——systemd-run transient unit stdout/stderr 走 journal socket 非文件，raw 永空 hdrs 永无=验证车间恒「步进未出」；根修=cgroup 叶件取 .service 名+ journalctl --user -u --since <pid起> 补数据源
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: [生产取证]
evidence_refs:
  - type: doc
    ref: tools/pipewatch/pipewatch.py
  - type: doc
    ref: tools/pipewatch/pipewatch_step_test.py
---

## 事实/症状

2026-12-06 业主看 pipe 验证车间只得「在跑Nmin(步进未出)」零信息——
O-70110/O-70160/O-70170 三轮验证全程步进未出（工单 O-70200 实证锚）。
表面问=「systemd-run 起的验证单元 pipewatch 恒不显示步进」。

## 根因或策略解释

取证分层（/proc 实证+journalctl 实测，非理论推断）：

- **fd/1 实形=socket 非文件**：`systemd-run --user --unit=X`
  transient service 的 stdout/stderr 由 journald socket 承载——
  `/proc/<pid>/fd/1 -> socket:[inode]`，`os.readlink` 得
  `socket:[...]` 不是路径。scan() 以此当 log 路径→`startswith('/')`
  即假→raw 永空→`── ` hdrs 永无→步进投影死（pipewatch.py 原:50）。
- **stderr 同径入 journal**：check_all `step()` 本就 `>&2`——
  journal 双流皆收（`-o cat` 只出 MESSAGE 文本，stdout/stderr
  行同混）——数据本就在，只是读错面。
- **cgroup 叶件=unit 名**：`/proc/<pid>/cgroup` 末段
  `.../app.slice/<unit>.service`——transient unit 名可机械解析；
  叶件非 `.service`（session/tmux scope）时 journal 无本单元流，
  如实空不误读父件。
- **--since 按 pid 起刻截**：长命 unit（o-land-queue.service 跨
  多次激活）journal 累积历史——`--since <pid起-2s>` 只收本跑，
  防旧跑 `── ` 头混入步数；etimes→起刻换算粒度 1s+2s 缓冲足够
  覆盖首步（首步耗时≫秒级）。
- **修法裁定=②journal 径**（spec 三候选）：①check_all stdout tee
  落盘=给每跑添文件面+戳域语义扰动；③混合=无谓双源。journal
  本来就有全量——只修数据源不动 render 契形（bar/pct/step N/M
  /curstep/等锁判词逐字未动）。

## 处置

`verify_raw(d)` 单源函数（pipewatch.py）：fd/1 落真文件→文件径
（原语义零回归）；否则 unit=`.service` 叶件→`journalctl --user
-u <unit> --since <YYYY-MM-DD HH:MM:SS> -o cat --no-pager -q`。
scan() 仅在 log 非文件时解 cgroup 叶件存 `unit` 键；同 wt 多
pid（父壳+闸段关域子壳同 cmdline——O-70180 形）取小 pid=最早
起壳保 --since 窗最大。进度账 flow 与车间实态两处消费点同走
verify_raw。gen_loop inotifywait 径不变（socket/pipe 本就不入
watch 集→60s 拍地板如实）。

## 证据

- check: `python3 tools/pipewatch/pipewatch_step_test.py`
- result: PASS=6 FAIL=0——systemd-run 假验证单元实证 fd/1=
  socket:[inode]、unit 解析、journal 径 hdrs=2 条、curstep=
  fake-beta-step 正确；文件径优先级+无源空集对照在案。
- ref: 工单 O-70200 +ops_event 接票行；pipewatch_reconcile_test
  PASS=12 FAIL=0（O-70160 五面闭路零回归）。

## 反证条件

- check: systemd-run --user transient unit 在跑时 `/tmp/
  pipeline-status.txt` 验证车间仍显「步进未出」且 journalctl
  --user -u <unit> 实有 `── ` 行
- falsifies_when: journal 可读但 hdrs 仍空=解析/过滤面另有病灶
  （如 journal 截断/编码），根修需重审

## 适用边界

- 非 systemd 径（手工 bash check_all.sh 无重定向）stdout 归 tty
  无任何可读面——步进未出如实（无源不编数，契形既定）。
- `--scope` 型验证（stdout 归调用方不入 journal）fd/1 若是文件
  走文件径、是 socket/tty 则无源——scope 本就非 transient
  service 语义，如实空。
- journal 保留窗过期的超长跑（>journal 留存）早段 hdrs 可能缺——
  curstep 取末条 hdrs[-1] 仍正确，计数偏小如实呈现。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：监视面读径修复非钱径/探测面——无对应 gauges.tsv 谱系；
  运行实证面=pipewatch_step_test.py 桩测（check_all script-light
  档随 pipewatch.py 变更自动跑 *_test.py 配套谱）。
