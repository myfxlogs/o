# O-69600 管道吞吐根修——锁考古·N 槽并行·施工供给量表

日期：2026-12-05。案由=业主裁「这才是病根」：复审过的票推支到上产半天到一天，
验证队列常态化排到后半夜；施工席=唤知会话间歇打工。

## 件① 锁的考古与真实约束测绘

### 锁谱全图（check_all.sh fd 域）

| fd | 锁件 | 域 | 语义 | 本票处置 |
|---|---|---|---|---|
| 6 | /tmp/o-checkall-machine-global.lock | 全机 | #53534 整机串行（7200s 上界） | **退役→回退档** `CHECK_ALL_MACHINE_LOCK=1` |
| 9 | /tmp/o-check_all-<TOPKEY>.lock | 同 checkout | 阻塞等锁 1800s | 不动 |
| 7 | /tmp/o-check-green-<SHA>.lock | 同 SHA 戳域 | 戳互斥 2400s | 不动 |
| 10→11..15 | /tmp/o-checktest-global.lock → /tmp/o-checktest-slot-<i>.lock | go test 谱 | 全局单槽 → **N 槽信号量** | 本票改造 |
| 8 | testdb_lease 持锁 fd | 测试库 5 端口池 | 租约独占 | 不动 |

另：GOCACHE=/tmp/gocache-<TOPKEY> 按 checkout 分家（T-0466）；戳落 git-common-dir。

### 等锁实证（ops_event event='等锁'，近 7d）

| 锁型 | 行数 | 说明 |
|---|---|---|
| fd6 整机互斥 | 198 | 全脚本串行——每跑一张票整机只一条 check_all |
| fd10 全局谱 | 202 | go test 段二次排队（fd6 到手后仍要等谱） |
| fd9 TOPKEY | 12 | 同树重跑 |
| 其他 | 9 | — |

### 真约束判定（业主血脉：序列化真因=迁移号抢号）

并行分支各抓「下一个 fin 号」必撞号——撞号=embed init panic=二进制起不来。
fd6 整机串行的真实功能=**按落地序安全配号**，非机器资源保护。
机器资源面实测：testdb 已五库分片+租约制（schema 隔离天然 ≥N 槽）；
go build cache 按 checkout 分家；OCI 构建 io 与 check_all 无涉。
唯一真实资源约束=test 谱并发度：5 端口×-p12=60 测试二进制抢 CPU/IO
→pgx 帧超时 env-contention 假红（#24623 六连实证）。

**结论**：fd6 保守度远超真实约束——非测试段全是只读面（文件扫/只读
prod 查询/append-only INSERT），可变态面仅 test 谱，已由租约+戳域
各自隔离。真约束在号分配机制，解法=`scripts/mig_next.sh`（占用集
三源并集→建议号），号撞仍由 check_migrations ①+land_queue 合流闸兜底。

## 件② 验证并行制落地

`scripts/checktest_slot.sh`（source 件）：槽=/tmp/o-checktest-slot-<i>.lock
（i∈1..N，O_CHECKTEST_SLOTS 缺省 2，钳 [1,5]=testdb 池宽）；槽 i→fd 10+i
固定谱（11..15），run_go_test 对子进程 `11>&-..15>&-` 防继承持锁 fd
泄漏饿死邻槽（#24623 防泄律扩域）。全忙→sleep10 粒度重试至
O_CHECKTEST_GLOBAL_WAIT 缺省 5400s（同旧上界）超时 fail 报各槽 holder
不假绿；等锁观测 oe_lock 同形（WAIT_CB 缝）。失败隔离=槽独立 OFD，
一路崩 flock 随进程亡自释只放本槽。

N=2 依据：双谱并发=2×5 端口租约（池宽 5≥2）+24 测试二进制对 12 核
IO 主导谱可承受；env-contention 标判机制保留作超载实证闸。

**过渡期注意**：旧码在飞支仍持 fd10 全局锁而不认槽件——新旧混跑期
并发谱上界=新 N 槽+旧在飞数（有界，至各支 rebase 后归一）。
回退档 CHECK_ALL_MACHINE_LOCK=1=事故应急径（fd6 语义逐字保留）。

验收锚：`checktest_slot_test.sh` 11/11（并行各得/互斥超时/释槽复得/
钳制/接线钉）；`check_all_mutex_test.sh` 7/7（回退档阻塞+缺省档放行
双行为钉）。

## 件③ 施工供给形态量表（ops_event 实测，近 7d）

| 指标 | 值 | 判读 |
|---|---|---|
| 接票→施工收口 | n=57 avg 0.8h / p50 0.6h / max 2.8h | 施工环本身不慢 |
| 施工收口/日 | 7–18（当日 18 收 16 领） | 供给与领取基本均衡 |
| 收口间隔>4h 空窗 | 10/86（11.6%），max 12.8h | 间歇唤知的固有空窗 |
| 在飞 WIP | ≈6 票 | 未见堆积 |
| 等锁行 | fd6 198 + fd10 202 /7d | **瓶颈在验证串行不在施工供给** |

**评估建议**：数据不支持常驻施工席——收口速率跟得上领取，瓶颈是
验证排队（件②已解）。间歇唤知形态保留；复看触发线=连续 3 日
收口<领取×0.7 或空窗率>25% 时再议席位形态（防席位洪灾同 69200
预算闸律——供给扩张先过经济闸）。
