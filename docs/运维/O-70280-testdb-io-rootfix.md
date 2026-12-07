# O-70280 testdb IO 争抢根修——持久性关闭+tmpfs+并行度复校

日期：2026-12-07。病灶=全谱 go test 大包集群并行打同一 testdb postgres，
所有包 IO 汇聚同一磁盘同一 PG 实例——O-70260 修 ledger setup 税
（1800→234s）之后，IO 争抢是全谱耗时最后物理瓶颈（2026-12-06 实证：
独占全谱 25min+，并行验证撞锁双超时）。

## 取证（施工前实测，不猜）

- **搭建面**：`docker-compose.yml` 只声明 `o-postgres-test`(5434)，数据挂
  named volume `o-pgdata-test`（落 `/var/lib/docker/volumes` 磁盘面）；
  字母族 `b..e`(5435..5438) 为历史 ad-hoc `docker run` 容器，各自匿名卷，
  同磁盘面。
- **数据目录 mount 形态**：五实例均 `volume`→宿主磁盘；`docker inspect`
  `.HostConfig.Tmpfs` 全 `null`。
- **PG 持久性**：五实例 `current_setting('fsync')`/`synchronous_commit`/
  `full_page_writes` 全 `on`——每个事务/检查点都在等测试盘刷。
- **check_all 并行度现状**：`run_go_test` 未显式传 `-p`（Go 缺省=
  GOMAXPROCS，受 env 漂移影响）；go test 槽数 N=2（`verify.test_slots`）。
- **库体积**：五实例 `o_test` 42–96MB——tmpfs 4g 上限余量充足。

## 修法（三件齐）

1. `docker-compose.yml` `x-testdb-common`（五实例统一）：
   - `command: postgres ... -c fsync=off -c synchronous_commit=off
     -c full_page_writes=off`（测试库 disposable 零恢复价值；崩溃即重建）；
   - `tmpfs: /var/lib/postgresql rw,size=4g`——数据目录 RAM 盘，PG 写
     不再触磁盘；容器重建即清零；
   - 字母族 b..e 入 compose（`profiles: ["testdb"]`——裸 `docker compose
     up` 不拉起；5435 在 OCI 与生产 `o-postgres-md` 冲突，族名闸保留）。
2. `scripts/testdb_provision.sh`（体检/重建机械径）：
   - `--check`：逐件验「容器在/运行/health=healthy/数据目录 tmpfs/
     command 持久性三关/活体 GUC=off|off|off」，漂移=rc1 可观测；
   - `--recreate`：先闸「在途 testdb 租约」与「宿主端口被非本族容器占用」，
     再按 compose 声明面 `--force-recreate` 漂移件，建后 health+活体复检。
3. `scripts/check_all.sh`：go test `-p` 显式复校 CPU 核数
   （`O_CHECKTEST_GO_PARALLEL` 可覆写，钳 [1,64]）——同机同谱可比，
   `GOMAXPROCS` env 漂移不再静默改并行度。
4. `scripts/check_all.sh`：bridge-audit 与测试段并置——桥域对账是只读
   SSH 实查（约 250s 固定成本），与 testdb/go test 零共享面；旧串行序
   的墙钟=test+bridge 相加，IO 根修后仍被固定税压过 8min。改后台跑
   （fd 6..15 全关，同免疫子壳纪律），测试段毕后盖戳前 `wait` 取真 rc
   ——审计语义/失败语义零变，墙钟=max(test,bridge)+恒件。

## 验收实测（硬指标）

以下「前」=`e95ea7573`（O-60940 后基线）独占全谱；「后」=本票代码
`f0bf5dfb`（含上游 `7da5cd6a` 合流；最终收口 sha 仅多本文件数字，
代码同树）全谱（`CHECK_ALL_FORCE_FULL=1`），ops_event
`量表/ticket=check_all_run` 机读行同源。口径：**硬指标按 wall
（独占，slotwait=0）判**；test=go test 段实测，单列归因。前后两跑
均同机同 check_all 语义（检查项集合不变，仅件④改并置调度）。

| 跑次 | sha | mode | wall | slotwait | test | top3 步耗时 |
|---|---|---|---|---|---|---|
| 前（施工前 12-06 23:42Z） | `e95ea7573` | full | 1439s | 0s | 1163s | go test 全谱:1163s \| bridge-audit:240s \| migrations:11s |
| 后（本票 12-07 00:33Z） | `f0bf5dfb` | full | **475s** | 0s | **419s** | go test 全谱:419s \| bridge-audit(并行):243s \| go build:25s |

- 硬指标：wall 1439s→**475s ≤ 480s（8min）**，3.0×；test 段
  1163s→419s，2.8×。`-p=12` 已显式入行（`p=12`）。
- 逐包对拍（同 `ok` 行）：`o/cmd/core` 1097.7s→399.2s；
  `o/internal/projector` 753.2s→289.0s。
- 后跑非真空窗红利：同刻邻谱 O-73678（merge-scoped，test=459s）在跑，
  wall 仍 475s——IO 税拆除后两谱并存不互毁。
- 形态实证：`scripts/testdb_provision.sh --check` 五实例全绿
  （tmpfs 4g + 活体 `off|off|off` + healthy）。

## 并行双验证（不撞 timeout）

| 跑次 | sha | 起跑 | wall | slotwait | test | rc/戳 | 重包实跑 |
|---|---|---|---|---|---|---|---|
| A | `f0bf5dfb` | 08:38:07 | 335s | 0s | 260s | rc0 ✅ `check-green-f0bf5dfb…` | cmd/core 92.3s |
| B | `59f458d8` | 08:38:06 | 301s | 141s | 94s | rc0 ✅ `check-green-59f458d8…` | cmd/core 215.6s / projector 160.7s |

两跑同刻发起，A 占槽 1+租约 5435、B 占槽 2+租约 5437（各一槽一库）；
均 `mode=full`、`.mode` 无 `env-contention` 标、无 `panic: test timed out`。
B 的 slotwait=141s 系邻谱/残槽候位（非 A/B 互斥）；B 段部分包命中 Go
测试缓存，重包 `cmd/core` 仍实跑 215.6s——并行双验证无超时。

判据：两条不同 SHA 的全谱 check_all 同刻在跑（各占一槽一库），均绿戳；
无 `panic: test timed out`、无 `.mode env-contention` 标。以上满足。

## 运维径

- 体检：`bash scripts/testdb_provision.sh --check`（漂移=rc1，逐件报原因）。
- 重建（择空窗；在途租约/端口冲突会拒）：`bash scripts/testdb_provision.sh --recreate`。
- 旧磁盘卷 `o-pgdata-test` 已不被 compose 引用（历史数据保留），人工回收：
  `docker volume rm o-pgdata-test`。
- 禁线遵守：本修全落 `o-postgres-test` 族；生产 `o-postgres`/`o-postgres-md`
  配置零触。测试覆盖零降——只改存储/持久性/并行度，不删不改用例。

## 取证命令

```bash
# 形态+活体 GUC
bash scripts/testdb_provision.sh --check
for c in o-postgres-test o-postgres-test-{b,c,d,e}; do
  docker exec "$c" psql -U o -d o_test -Atc \
    "select current_setting('fsync'),current_setting('synchronous_commit'),current_setting('full_page_writes')"
done
# 耗时历史（前后对比机读源）
psql "$FIN_PG_DSN" -Atc "select ts,note from ops_event
  where event='量表' and ticket='check_all_run' order by ts desc limit 20"
```
