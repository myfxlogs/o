---
schema_version: 2
id: batch-reattr-nonatomic-halfstate
title: 批量重写+审计行 autocommit 链式=半账——注释承诺事务语义必须实现同事务
kind: pitfall
risk: high
status: verified
keywords: [transit仲裁, arbitrateLockedEvidence, autocommit, 半账, 审计行同事务, writeTransitReattr, 超龄stuck触发可达]
scope: [internal/ledger/transit_evidence_arbitrate*.go, transit_venue_evidence.go, 批量账面重写通用]
source: 工单O-100000 COS复审——O-99997 仲裁注释承诺「双边 evidence+settled 同事务重写+audit transit_reattr」而实现=每 intent 单独 pool.Exec autocommit+审计行另写，中途失败留 holder 已释/owner 未收/有账无审计中间态；另 settle 两处早退（oldest.IsZero/items==0）使超龄 stuck 仲裁在特定形态不可达
---

# 批量重写链+审计行分写=半账——注释承诺的事务语义必须实现兑现

## 病灶（O-99997→O-100000 复审实证）

`arbitrateLockedEvidence` 让渡判定是全有或全无（覆盖闸），但**落账**
逐 intent `pool.Exec` autocommit+`auditTransitReattr` UPDATE 后另写
ops_event——N 个 dirty intent 中途任一写败=前序已提交后序未落：
holder 证据已释 owner 未收证，或 intent 已改写审计行缺席。注释写
「同事务重写」而实现是链式 autocommit——**注释承诺≠实现语义**，
生产自愈拍可能收敛掩盖，但审计完整性已破。

连带病灶：触发面补丁挂在 `len(items)==0`/`oldest.IsZero()` 两早退
**之后**——全员超龄 stuck（72h 界外）或零 eligible 形态下仲裁整段
不可达；而 72h 界本意只管「新 bill 参赛」不管「旧 frozen 锁证归位」。

## 判式

- **多写同成败=真事务非链式**——批量账面重写+对应审计行必须
  `pool.Begin` 单事务（或证明等价的分组并书面说明链式语义为何仍
  安全）；审计写件抽 execer 接口（pool/tx 同形 Exec），tx 径写败
  **上抛回滚**不 warn 降级——「有账无审计」要结构性消除非靠自愈。
- **界的作用域=参赛资格非存量归位**——「新凭据竞争窗口」（72h/
  deadline+grace）只约束新 bill 入场；既有 frozen 锁证归位/仲裁
  不承担该界。触发判据须覆盖「界外存量」形态——早退条件逐一问：
  「此 return 是否也掐死了不依赖新参赛的归位路径？」
- **注释即契约**——承诺「同事务/原子」的实现被复审对拍；修实现
  满足注释，禁放宽注释迁就实现（验收④明文）。

## 落点（O-100000）

- `transit_evidence_arbitrate_write.go`：`writeTransitArbitration`
  整次仲裁单事务——全部 dirty intent 重写+locked_yield 审计行
  同事务成败，id 升序定序防死锁；`writeTransitReattr` execer 抽象
  （`transitWriteExecer`=pool/tx 同形）。
- `transit_venue_evidence.go`：`oldest.IsZero()` 只免新 bill 扫描
  （ownEv ANY 兜底照跑）；`len(items)==0` 不早退（空集主环自然
  零操作，仲裁尾段可达）。
- 测试锚：`transit_evidence_arbitrate_o100000_test.go`——UPDATE
  注入失败全批回滚+拆触发器阳性对照防假绿；超龄 stuck+零
  eligible+无扫描窗仲裁可达+闭环。
