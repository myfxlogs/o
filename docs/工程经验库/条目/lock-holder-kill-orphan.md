---
schema_version: 2
id: lock-holder-kill-orphan
kind: pitfall
risk: medium
status: verified
keywords: [flock, 持锁, orphan, 锁泄漏, fd继承, kill子壳, 时限自清, 测试桩, check_all, 互斥锁, 工单53534]
scope: [flock 锁测试桩, 持锁 holder 构造形, 子壳 kill 语义, fd 继承与 OFD 锁]
summary: 测试桩构造「外部持锁者」用子壳加 kill 形=锁泄漏母——kill 子壳 PID 不杀其 flock/sleep 子进程，orphan 继承 fd（同一 OFD）续持锁或永续等锁归 init，锁泄漏静默毒全局互斥。holder 必须用时限自清形（flock -w N 加 sleep N 自然寿终），禁 kill 依赖。
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: []
evidence_refs:
  - type: task
    ref: 工单#53534（checkall-concurrency-mutex——整机互斥闸）
  - type: doc
    ref: scripts/check_all_mutex_test.sh（时限自清 holder 形+设计约束三件注释）
---

## 事实/症状

工单#53534 写整机互斥桩测时初版 holder 用「子壳内 flock 加 sleep，
测试尾 kill 子壳 PID」形。谱外首跑 5 案绿，但 ps 复查捕获两尸：

```
flock -x 6   ppid=1（init）——子壳早死，flock 子进程脱管永续等锁
```

病理链：`( exec 6>锁; flock -x 6; sleep 60 ) & PID=$!` 形中，flock
是子壳 fork 出的独立子进程；`kill $PID` 只杀子壳——flock/sleep
成 orphan 归 init。**orhpan 继承 fd6=同一 OFD**：若已持锁则续持至
自身寿终（不可控）；若等在锁上则成永久排队者——获锁瞬放虽无害，
但「已获锁后 sleep 段 orphan」形=锁泄漏实害：全局互斥锁被尸持，
后续所有跑阻塞至超时红——正是 53534 本票要灭的并发病在测试桩里
复生（病害同族：杀不净的持锁者）。

## 根因

flock 锁=OFD（open file description）语义：锁不属于进程而属于
「打开的锁文件句柄」——任何继承该 fd 的进程存活即持锁。kill 父壳
只断一根 fd 引用，子进程继承的 fd 引用令 OFD 存活=锁不放。
「kill 了 holder」的直觉在 fork+fd 继承语义下不成立。

## 修法（免疫形）

holder 用**时限自清形**，禁 kill 依赖：

```bash
( exec 6>"$LOCK"; flock -x -w 40 6 && sleep 35 ) &
# 获锁则持 35s 自然寿终；等锁超时 40s 自灭——两径皆有界，零 orphan
```

配套判：测试断言全在 holder 寿终窗内完成（时序包线注释在码），
尾段 `wait` 只收尸不 kill。

## 判据/口径

- 任何「构造持锁者」的测试桩：holder 生命周期必须有界且自备（
  sleep N 自然终/flock -w 超时终），禁依赖外部 kill 清理。
- 需要「杀持锁者验释锁」语义时：kill 后必须复查 `fuser 锁件` 零
  holder 才算数——且优先改设计绕开（释锁语义归 flock 机制本身，
  scratch 件纯验即可，不必在真锁上杀尸验）。
- flock OFD 语义副产品：父持锁时子孙全继承 fd——嵌套调用同锁
  必冲突，这正是整机互斥防嵌套死锁的设计地基（同件同语两面）。
