---
id: per-test-migration-tax-shared-schema
title: 逐测随机 schema+全链迁移重施=测试时长 70-80% 税——ShareMain 共享面根治+序列巧合暗雷（O-70260）
kind: pit
date: 2026-12-06
source: 工单O-70260 ledger 测试 566s→1800s 超时堵落地链根修——internal/ledger 五包实测 586s→62s
---

# 「每测一张新 schema」把迁移链成本乘进每个测试——共享 schema 是既有解非新造

**病灶**：`internal/ledger` 五包（ledger/report/funding/holding/
retention）~35 测试函数零 TestMain——每次 `testutil.Pool(t)` 走
`poolIsolated` 旧径：随机 schema+fin/md 全链迁移（343+ 件）+
DROP CASCADE。实测分包：ledger 321.7s / funding 155.6s / report
65.6s / retention 24.4s / holding 19.0s——迁移重施是绝对大头，
测试体本身只占零头。check_all `go test -timeout=1800s` 下
`./internal/ledger/...` 实测逼近超时线，落地链被单包拖死。

**根因**：`testutil` 早有 `ShareMain(m, ShareSpec{...})` 共享径
（工单#26108 立案，earn/guard/portfolio/hunger/lifecycle/riskcap/
escpost/probeinfo 八包先例在案）——包 TestMain 建面一次+每测
Pool 定向清表（app_config 快照复位+SeedRestore DELETE+INSERT
还原种子+Reset DELETE），语义对齐旧径「每调新 schema」但免
全链重施。ledger 族是漏迁的末批——非能力缺失是覆盖缺口。

**修法**：五包各落一 `main_test.go` ShareMain——Domains 按测试
Migrate 面（retention=md+fin 余=fin）、SeedRestore 全量列
（写面并集+fin 族 FK 邻表子→父序+ops_event 触发器波及表全谱）、
NoTrigger=ops_event/ops_event_act（触发器群重放副作用旁路，
earn/guard 同径）。**清单宁宽勿漏**——多列的代价是每测几条
DELETE（~1ms/表），漏列=跨测渗漏假绿。

**连带实证（共享面才暴露的暗雷）**：`TestFundCcyOpenLegBase`
把 `fin_position.id` 当 `fin_order_leg.execution_id` 喂 FK——
旧径每测新 schema 序列同刻归零，pid==xid 序列巧合恒成立；
共享面序列跨测续走，两序列漂移即 23503。**凡「靠两序列同刻
对齐」的测试在共享径下必炸**——修法=改用真 execution_id
（语义本就如此，pid/cpid 是笔误）。排查同类：grep 各包测试
`RETURNING id` 后被当异表 FK 用的位置。

**推广一（税在 setup 不在体）**：测试包时长画像先分「建面/
迁移/setup」与「断言体」——凡 per-test 重建 schema/全链迁移/
外部 fixture 的径，先查 ShareMain/共享 fixture 既有解再谈
并行度。判据：`go test -json` 或包内计时分离 setup vs body。

**推广二（桩件行界）**：`testrun.sh` 曾 `tr '\n' ' '` 把
`docker ps` 容器名压单行，而 `testdb_lease_acquire` 按行锚
grep 池名——压平=池名永空=DSN 不注入=DB 测试静默 skip 径。
**喂行锚消费面的数据禁压平**；check_all.sh 同款调用保
行界是正确先例。

**反证条件**：若未来迁移链改增量式/物化快照使全链重施成本
可忽略，或 ShareMain 清表清单维护成本超过重建成本（表谱
剧变+清单漂移），可退；序列巧合测试若全量改显式 id 绑定
则暗雷面消。

## 证据

- check: `scripts/testrun.sh ./internal/ledger{,/report,/funding,/holding,/retention} -count=1`
- result: 321.7/65.6/155.6/19.0/24.4s → 30.0/8.1/14.4/3.8/5.4s（合计 586s→62s）
- ref: worktree /opt/o-wt/70260-ledger-driftfix internal/ledger*/main_test.go

## 适用边界

- Go 测试+testutil.Pool 隔离径的包；其它仓/语言的 per-test
  fixture 重建同理但件名不同。

## 伴生量表（T-0332）

- gauge_name: ops_event 量表 ticket=ledger_test_dur
- class: 测试基建耗时
- query: SELECT note FROM ops_event WHERE event='量表' AND ticket='ledger_test_dur' ORDER BY id DESC LIMIT 1
- threshold: 单包 go test 时长 >600s=膨胀复发警（check_all 1800s 超时线之半）
