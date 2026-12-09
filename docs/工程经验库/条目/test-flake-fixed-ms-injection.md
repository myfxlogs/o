---
schema_version: 2
id: test-flake-fixed-ms-injection
kind: pitfall
risk: medium
status: verified
keywords: [flake, 时敏测试, time.After, 调度竞态, 确定性注入, afterTransfer, redeemSettleWait, check_all假红, O-71040, O-81783]
scope: [internal/earn/earn_test.go, internal/earn/redeem_async.go, go test, check_all]
mech: [mech#名册盲]
immune_layer: []
summary: 测试用 time.After(固定ms) 注入异步事件=调度竞态假红——并发 check_all 下 goroutine/timer 无毫秒级调度保证，产品行为正确仍判 FAIL；修法=事件驱动确定性注入（fake API 落账后同步回调缝），墙钟仅留安全界；同族墙钟必需径（超时语义本身）放大窗+注释论证调度免疫
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [测试flake, 异步到账桩, check_all并发, 钱径相邻测试]
evidence_refs:
  - type: ticket
    ref: O-71040
  - type: doc
    ref: /tmp/landpipe-O-70870-logs/check_all.log、/tmp/ck70870-merge.log、/tmp/landpipe-O-70980-logs/check_all.log 同断言「到账等待逾 300ms」三处实证
  - type: doc
    ref: internal/earn/earn_test.go TestRedeemAsyncPartialBatchesNoResubmit
---

## 事实/症状

`TestRedeemAsyncPartialBatchesNoResubmit`（O-81783 验收桩）在多份
独立 check_all 日志反复红：`到账等待逾 300ms`——产品行为正确
（分批到账/单次赎回/分批划转全对），纯测试时敏假设失败。机制：
goroutine `time.After(8ms)` 注入第二批到账，`redeemSettleWait=300ms`
轮询窗等它；高并发下 8ms 定时器可被饿到 >300ms=必然超时判负。
同断言已烧掉 O-70870/O-70980 等 direct 钱径票的 verify attempt。

## 根因或策略解释

「固定毫秒延迟后注入事件」把**调度器延迟**当成了**业务时序**——
测试 oracle 依赖「8ms 内定时器必触发」这一平台不保证的假设。
Go 调度器在 GOMAXPROCS 打满+syscall/GC 停顿下，timer goroutine 唤醒
延迟可达数百 ms 级。凡「先 sleep 固定值再注入、主流程有界等待」
的组合都是同一竞态形——sleep 方和等待方共享同一调度资源，负载
越高越容易双输。

## 处置

① 注入事件化：fakeAPI 加 `afterTransfer` 同步回调缝——
`AssetTransfer` 落账后立即回调，测试在「首笔 funding→trading
划转=2.25 partial 实锤」事件上 settle 450 尾批。事件序=产品真实
序（partial 确认→尾批到账→下轮轮询见全量），零 timer 零 goroutine。
② 成功径安全界放宽：`redeemSettleWait` 8ms 竞态注入改 2s 纯兜底
——确定性注入后成径两轮迭代即返，窗只兜真挂死。
③ 同族墙钟必需径（`TestRedeemAsyncPartialTimeoutLeavesEvidence`——
产品 deadline=`time.Now()` 本质墙钟不可事件化）：窗 8ms→500ms，
poll 1ms→5ms。论证：首轮迭代=2 fake 读+1 笔 transfer(PG 写)最坏
调度延迟须 <窗；后续 movable 恒 0=纯内存迭代，窗长只加真实耗时
不加竞态面。spec③留痕径执行。

## 判读要点

- 测试里 `time.After(小常数)` 注入异步事件=调度竞态种子——优先
  找「事件已发生」的同步点（fake 回调/chan/计数谓词），把注入挂
  在事件之后而非时钟上。
- 「等待方有界窗 + 注入方定时器」双时钟结构必有一方输：注入定时
  晚=等待超时假红；注入定时早=可能早于前置状态就绪。事件驱动
  让两者共用同一因果序，竞态消失。
- 墙钟不可消的场景（测的就是 timeout 语义）按 spec③办：注释论证
  为何不可事件化+窗按最坏调度延迟设计（首轮迭代含真实 IO 的量级
  ×安全系数），禁拍脑袋放大。
- 验收口径：`-count=100` 全绿 + 并发负载下不再假红——flake 修复
  的证据是重复跑不红，不是单次绿。
