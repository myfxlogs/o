---
schema_version: 2
id: test-pg-durability-io-tax
kind: pitfall
risk: high
status: verified
keywords: [testdb, o-postgres-test, postgres, fsync, synchronous_commit, full_page_writes, tmpfs, go test, check_all, IO 争抢, 持久性税, 测试库, 全谱耗时, docker-compose, testdb_provision]
scope: [docker-compose.yml, scripts/testdb_provision.sh, scripts/check_all.sh, scripts/testdb_lease.sh, o-postgres-test 族 5434-5438]
summary: 测试 PG 的持久性三关+磁盘数据目录是无回报 IO 税——测试库 disposable，fsync/synchronous_commit/full_page_writes 全关+数据目录 tmpfs 后全谱 go test 的 PG IO 争抢根除；正确形态须有体检/重建机械径防静默回潮
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: doc
    ref: docs/运维/O-70280-testdb-io-rootfix.md
  - type: commit
    ref: a745dc901
  - type: server_fact
    source: postgres
    query: SELECT ts,note FROM ops_event WHERE event='量表' AND ticket='check_all_run' ORDER BY ts DESC
    observed_at: 2026-12-07T00:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

全谱 `go test ./...` 的大包集群（risk/ledger/pgstore/hunger/dcdexec 等）
并行打同一 testdb postgres：所有包 IO 汇聚同一磁盘同一 PG 实例。O-70260
修 ledger setup 税（1800→234s）后，全谱仍是 19–25min+，且两验证并行时
撞 `panic: test timed out`/pgx 栈超时。

取证（2026-12-07，本机五实例）：

- `docker-compose.yml` 的 `o-postgres-test` 数据挂 named volume 落
  `/var/lib/docker/volumes`（磁盘）；字母族 b..e 为 ad-hoc 容器+匿名卷，同磁盘；
- 五实例 `fsync`/`synchronous_commit`/`full_page_writes` 全 `on`；
- 库体积 42–96MB——磁盘 IO 与容量无关，纯粹是「每条测试事务等刷盘」的税。

## 根因或策略解释

测试库的数据没有恢复价值：测试 schema 由 testutil 每次自建，坏了重建
即可。持久性（fsync 三关）是为崩溃后可恢复服务的，对 disposable 测试库
是**无回报的 IO 税**；数据落磁盘又把所有并行包的写汇聚到同一物理瓶颈。
两个税叠加=全谱测试墙钟由 PG IO 主导，而不是 CPU/用例本身。

修复=把测试库变成**内存态**：

1. `fsync=off`+`synchronous_commit=off`+`full_page_writes=off`——提交不等
   刷盘、不做整页写保护；
2. 数据目录 `tmpfs`——PG 数据/WAL 全在 RAM，重建容器即清零；
3. `go test -p` 显式按 CPU 核数复校——IO 瓶颈拆除后并行度不该再被
   `GOMAXPROCS` env 漂移或旧保守值压住。

**防回潮**：容器若被旧法（磁盘卷/持久性开）重建，性能会静默回潮。
正确形态必须落成机读体检/重建径（`scripts/testdb_provision.sh`），
声明面=compose 公共锚 `x-testdb-common`，活体 GUC 断言为最强证据。

## 处置

- `docker-compose.yml`：`x-testdb-common` 统一五实例——持久性三关关+
  `/var/lib/postgresql` tmpfs `size=4g`；字母族 b..e 入 compose
  （`profiles: ["testdb"]`，裸 up 不拉起，5435 生产冲突闸保留）。
- `scripts/testdb_provision.sh --check`：逐件验容器/health/tmpfs/command
  三关/活体 GUC；`--recreate`：先闸在途租约+端口冲突，再 compose
  `--force-recreate` 漂移件并复检。
- `scripts/check_all.sh`：`run_go_test` 显式 `-p`（缺省=CPU 核数，
  `O_CHECKTEST_GO_PARALLEL` 可覆写，钳 [1,64]）。
- `scripts/check_all.sh`：bridge-audit（只读 SSH 实查，固定 ~250s）改为
  与测试段并置——后台跑、盖戳前 `wait` 取真 rc；墙钟从 test+bridge
  相加降为 max(test,bridge)+恒件，审计/失败语义零变。
- 生产 PG 零触：`o-postgres`/`o-postgres-md` 不在改动面；测试族端口白名单
  5434–5438 不变。

## 证据

- check: `bash scripts/testdb_provision.sh --check`
- result: 五实例全绿——tmpfs + `off|off|off` 活体 GUC + healthy（2026-12-07）
- check: `CHECK_ALL_FORCE_FULL=1 bash scripts/check_all.sh`（独占全谱）
- result: 前 wall=1439s/test=1163s → 后 wall=475s/test=419s（≤8min 达标；
  逐包 cmd/core 1097.7→399.2s）；明细见
  `docs/运维/O-70280-testdb-io-rootfix.md`「验收实测」；ops_event
  `量表/ticket=check_all_run` 有同源机读行（12-06 23:42Z / 12-07 00:33Z）
- ref: docs/运维/O-70280-testdb-io-rootfix.md；前置 a745dc901（O-70260）

## 反证条件

- check: 在 tmpfs+持久性关的族上跑全谱，test 段仍 >480s 且 top 耗时包为
  CPU 密集
- falsifies_when: IO 不是主要瓶颈（则本条的收益归因失效；需另画像）
- check: `testdb_provision.sh --check` 五实例全绿后单跑大包仍见 IO wait
- falsifies_when: tmpfs 挂载未生效或 PG 实际读写在别的磁盘面

## 适用边界

- 仅测试 PG 族（`o-postgres-test` + b..e，端口 5434–5438，库名 `o_test`/
  `o_test_s<N>`）——生产 `o-postgres`/`o-postgres-md` 禁套（持久性=真钱账
  底线，不可关）。
- tmpfs 上限按宿主 RAM 定：本机 4g/实例×5=20g 上限，实际库 <1g；RAM 更小的
  盒子须先核内存再套。
- 测试库崩溃/容器重启=数据清零属预期；依赖 testdb 跨跑持久态的测试不得
  依赖本形态（testutil 自建 schema 不受影响）。

## 伴生量表（T-0332）

- gauge_name: check_all 全谱 test 段耗时（ops_event 量表/check_all_run）
- class: 性能
- query: SELECT ts,note FROM ops_event WHERE event='量表' AND ticket='check_all_run' ORDER BY ts DESC LIMIT 20
- threshold: 独占全谱 `wall=`（slotwait=0）>480s 或 `test=` >480s 或
  top 出现 go test 全谱/bridge-audit 显著回潮 → 复跑
  `scripts/testdb_provision.sh --check` 查形态回潮并升件
