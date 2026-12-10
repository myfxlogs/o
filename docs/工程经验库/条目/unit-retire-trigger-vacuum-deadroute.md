---
schema_version: 2
id: unit-retire-trigger-vacuum-deadroute
kind: pitfall
risk: high
status: verified
keywords: [除编, dispatch, 触发面真空, 死信路由, wakebus, fin_econ_lesson, verdict, 裁定机, unit_registry, sem_matrix, fe7615467, O-100009]
scope: [scripts/cognition, tools/wakebus, deploy, migrations, docs/resident_units.txt]
summary: 派发单元除编只删 unit+脚本不扫消费面——事件路由表仍踹死单元=死信、周期触发面真空=目标链静默饿死（fin_econ_lesson pending 22 件/最老 69h+ 零裁定实证）；根修=死路由重指活 supervisor+窄触发拍重建+新机位三处登记（sem矩阵/日帽席/unit_registry）
first_seen: 2026-12-08
last_verified: 2026-12-10
skills: [生产取证]
evidence_refs:
  - type: server_fact
    ref: fe7615467 除编 o-cognition-dispatch/o-worker-dispatch/dispatch.sh/dispatch_worker.sh（业主令一网尽）——唤知机末次唤起 2026-12-08 13:33 UTC 与除编时刻精确重合，此后 49h+ 零唤起
  - type: server_fact
    ref: fin_econ_lesson pending=22（retire_postmortem×20+rootcause_diag+trade_postmortem）最老 2026-12-07 16:36 UTC，72h 内 verdicted=0；lessongate 只消费 verdicted=裁定停滞→族级死法永不入 canon
  - type: code
    ref: tools/wakebus/batch.go routeRow 工单/升件/完工回执/候审回执/打回复修 全路由已除编 unit——踹了等于没踹
  - type: code
    ref: internal/ledger/postmortem.go:33「verdict_tick 水印闸 pending>0 自醒」注释引用全仓无实现——设计悬空引用
  - type: commit
    ref: O-100009 fix/o100009-verdictwake——dispatch_verdict.sh（pending≥5∨最老>24h+冷却覆盖抑制+7975单飞+链哑升件哨）+wakebus 死路由归 o-cto-dispatch+fin_0396/0397 登记
---

## 情境

纪元3内联工程机除编（业主令）删的是「双机四件」：dispatch 单元+
扫描脚本。但消费面有三处不随删：

1. **事件路由表**（wakebus routeRow）仍把工单/升件/回执/打回踹向
   已物理清除的 unit——踹了=死信，事件面假装有唤起实则全丢；
2. **周期触发面**——凡由被删 dispatcher 扫的信号域（本案
   fin_econ_lesson pending→裁定席会话）触发真空，积压无声增长；
3. **设计注释悬空**——postmortem.go 引「verdict_tick 水印闸」为
   已存在机制，全仓无实现=幽灵引用误导后人。

## 判据/根修形制

- **死路由清偿**：routeRow 对已除编 unit 的引用要么剔除要么重指
  活 supervisor（本案归 o-cto-dispatch——O-99770 后 CTO 自闸判据
  在件，踹侧只保活路由）；桩测断言死单元零踹。
- **触发面重建选窄不选广**：不复活被删 dispatcher 全谱扫描，只建
  钉死域的窄触发拍（dispatch_verdict.sh 只扫 fin_econ_lesson
  pending 阈）——除编令的意图是收敛唤起面非清零能力。
- **幂等三件套照抄幸存形制**：源键/冷却覆盖抑制（唤起行载
  maxid= 当前积压键——同键已唤不重唤、新案破覆盖放行）+
  跨机 advisory lock 分域（7975 接 7969-7974 序列）+
  唤起败不抑下拍（冷却判据排除已配对唤起败的唤起行）。
- **新机位三处登记缺一不可**：ops_event_sem_matrix（唤起×裁定机
  ——不登记=sem 闸 loud 拒，fin_0356 复审机先例）+
  budget_gate 日帽计数席 IN 列表（漏=预算账瞎）+
  ops.unit_registry（漏=unit_watch 盲区，「入仓≠装机」O-99960
  同型）。
- **链哑独立哨**：cognition_dead 类探针只看升件处置不看业务链——
  「阈内∧N小时无唤起行」须在触发件内自带 escalate.sh 升件，
  结构性盲区靠件活自证不靠外部盯。

## 防再犯

- 除编/退役单元时**必扫三处**：事件路由表、周期触发消费面、
  设计注释引用——删件≠清账；
- 新 machine 席位（SEAT_MACHINE）入册清单：run.sh COG_ROLE 案 +
  budget_gate role 案 + 日帽 IN 列表 + sem_matrix 行 +
  seat-hosts.tsv 钉位 + resident_units.txt + unit_registry——
  七处对拍，漏一处=对应面静默哑。
