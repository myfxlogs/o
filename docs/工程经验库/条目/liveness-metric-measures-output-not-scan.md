---
schema_version: 2
id: liveness-metric-measures-output-not-scan
kind: pitfall
risk: high
status: observed
keywords: [活性判据, last_eval_ts, 指纹闸, md_eval_pulse, md_eval_beat, last_scan_ts, pulse_gate, eval_pulse_stale, O-54603, 17:15集体死亡误报, 监控撒谎]
scope: [internal/research/evalgate, internal/projector, cmd/core, md_eval_pulse, ops_event升件链]
summary: 活性监控拿「产出新鲜度」（版本史 INSERT max(ts)）当「扫描活性」判据——指纹闸下判词未迁合法冻结产出 ~24h，臂全活监控读成集体死亡；活性真信号=每卡必经的写径汇聚点节流心跳，须独立列分读+未接脉搏面保守阈回退
first_seen: 2026-12-03
last_verified: 2026-12-03
skills: []
evidence_refs:
  - type: doc
    ref: internal/research/evalgate/evalgate.go
  - type: doc
    ref: internal/projector/pulse.go
  - type: doc
    ref: cmd/core/pulse_gate.go
  - type: doc
    ref: migrations/md_1117_eval_scanbeat.sql
  - type: doc
    ref: migrations/fin_0308_eval_pulse_scan_ts.sql
related: [eval-card-as-proposal-bridge-gap]
---

## 现象

2026-12-03 17:15Z 前后 eval 族「集体死亡」告警面全亮——enabled 模板
脉冲行 last_eval_ts 齐刷超龄。实证复核：臂全活（journal 拍摘要在案），
非真死——指纹闸（#22904 SameFingerprint）下「判词+net_apr 未迁=跳
INSERT 复用旧 id」，版本史新鲜度=产出新鲜度而非扫描活性；叠加 1D
棒 ~16:00Z roll 间判词天然未迁，冻结窗 ~24h 是合法态。监控数据存在
（md_eval_pulse 行在刷），告警反射撒谎——「活性≠产出」语义病。

## 根因或策略解释

活性判据必须测「器官在不在干活」的真信号点，不是「干活产出了什么」
的副产品。fin_opp_eval 版本史是 insert-only 判词史——指纹闸合法
冻结使 max(ts) 与臂活性解耦。同类病灶通用形：任何「X 有输出才算活」
的监控，在输出被合法去重/冻结机制节流时必然误报。

## 处置（O-54603 三段式）

- 归因：17:15 事件定性=误报非真死，ops_event 归因行在案（id=55092）；
  dir_perp_mom 等臂无需复活动作——复活的根修=让监控说真话。
- 真信号面：`md_eval_beat`（md_1117）——evalgate.SameFingerprint
  单点闸（全族 fin_opp_eval 写径唯一汇聚点，每卡必经）节流 upsert
  last_scan_ts/beat_n（BeatInterval=10min，best-effort 独立 BeatPool
  绝不进调用方事务）；projector refreshEvalPulse 同拍桥
  md_eval_beat→SG md_eval_pulse.last_scan_ts（fin_0308 新列，
  to_regclass 探测表缺席跳过不炸滚动窗）。
- 判级闸：cmd/core/pulse_gate.go——扫表驱动（fin_opp_template
  state='enabled'∧enabled EXISTS，禁硬编码名单），last_scan_ts 鲜=活
  不论 eval 冻多久；NULL 回退 last_eval_ts 保守阈（未接脉搏面=旧
  语义）；age>阈=warn 载量表名单，age>2×阈=升件 eval_pulse_stale
  （escEdgeUV 指纹去重+复绿自闭）；gaugeDue 6h 量表心跳自证+expectDecls
  断供登记（watchdog 悖论由 expect_* 代管）；阈走 app_config
  research.pulse.{scan,eval}_stale_hours 热读键。

## 证据

- check: `go test ./internal/research/evalgate/ -run TestBeat`（上报/节流/池缺席三案）
- check: `go test ./cmd/core/ -run TestPulseGateStaleEscalation`（七案表驱动：深冻升件/warn 档/scan 鲜压 eval 冻=17:15 回归/candidate·未册静默/eval 回退阈/全鲜/复绿自闭）
- check: `go test ./internal/projector/ -run TestEvalPulseScanBridge`（beat→last_scan_ts 桥写+beat-only 零 pulse 行）
- result: PASS ×3（全真跑零 skip）
- ref: 工单 O-54603（/opt/o-research/prompts/O-54603-evalarm-revive-pulsegate.md）；ops_event#55074 接票/#55092 归因

## 反证条件

- check: 若 eval 写径出现 SameFingerprint 之外的 fin_opp_eval INSERT
  汇聚点（新臂/旁路写径）→ 脉搏面漏报=活性闸对该族失明——须把
  noteBeat 挂点随写径清单同步扩。
- falsifies_when: 出现「scan 脉搏鲜但臂真死」案例（SameFingerprint
  被调用但评估逻辑空转）——则「每卡必经=活性」判词破，需更深信号点。

## 适用边界

- 只覆盖「产出新鲜度被合法机制冻结」类活性误报；真死（进程亡/连接断）
  由既有面断流/心跳探针覆盖不在本条。
- beat-only 模板（零 eval 史）不产 pulse 行——enabled 模板皆有 eval
  史覆盖的现状假设成立；若未来出现「启用即零评估史」模板，闸对其
  结构性失明（last_eval_ts NOT NULL 语义不动的有界取舍）。
- 脉搏节流窗 10min×闸阈 12h——BeatInterval 上调不得超 scan_stale
  阈的 1/10（否则活性粒度劣化成误报源）。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：复发闸已钉在桩测侧——cmd/core
  TestPulseGateStaleEscalation 随 check_all 定向谱跑，判级回退/名单
  语义漂移即红；产线量表面=pulse_gate ticket gaugeDue 心跳行本身，
  断供由 expectDecls expect_pulseGateCheck 升件兜底——监控监控的
  闭环已在闸内，不另立外部 gauge）
