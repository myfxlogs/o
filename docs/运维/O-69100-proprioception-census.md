# O-69100 本体觉根修——全神经普查+脉象面交付档

业主令 2026-12-05「这就是最大的问题,这么多接口,这么多神经,这么多臂,
什么时候断了根本无人知道,需要做一个全面的普查,出一个根修的最优解
方案」。病种五型实证：A 数据陈腐(BTC 行情断数日)/B 心跳缺席(四席
timer 被拔无人知——缺席本身不可见最恶形态)/C 状态机卡死(budget 闩锁
粘住认知全灭 4h+)/D 结构性盲区(docs/ 前缀支对 landq 永隐形)/E 能力
缺失(网格读面不存在——O-68900 立案先例)。

## 三定律落地形

- **定律一 不变量定律**：不枚举故障形态（死路），登记每条神经的
  「功能不变量」——健康时世界上什么必须为真。三型模板：时序因果型
  （达阈→N 分钟内必有果）/交叉验证型（独立双源一致）/结果存在型
  （派生行存在且新鲜）。落点=`ops.nerve_registry` 每神经
  `invariant` 列一句成功定义——本票核心价值列。
- **定律二 死人开关定律**：守者守缺席非守健康。脉象面=登记册期望
  拍距 vs 末搏实测比对；watchdog 自身最小依赖（纯 SQL 读 fin 两表
  +escpost 写径），自身脉=fin_nerve_census 行新鲜度+o-core roster
  心跳+unit_watch 建制面三微环在案（递归不无穷——生物互盯同构）。
- **定律三 普查机生定律**：名册机器生成非手写。登记册=
  `app_config ops.nerve_registry`（fin_0333 种子 22 神经）+
  census 动态面（roster 在册器官全量并入+ops_event 近 7d 活跃席位
  黑户 diff）——双向 diff：登记而静默=病(vital=stale/nobeat);
  搏动而未登记=黑户神经(vital=unreg,病种 D 兼治)。

## 交付件

| 件 | 落点 | 说明 |
|---|---|---|
| ①普查账 | `fin_0333_nerve_census.sql`+`hunger/nervecensus.go` | fin_nerve_census 快照表（末搏/拍距/沉默/死因A-E/crit/不变量全列）+ProbeNerveCensus 6h 拍；ops.nerve_registry 机读登记册；resident_units.txt 拍距机读域指针 |
| ②脉象watchdog | `hunger/nervepulse.go` | ProbeNervePulse 同槽判读末拍 census：crit 死→escpost.Insert 升件 class=神经坏死 scope=nerve_dead_crit/*（惧值80即吃档）;noncrit→Observe 观测档+6h 同态节流；unreg/alive/na 不响 |
| ③搏动补装 | 本票机制件 | beat_src 方言 roster:/ops_sig:/ops_seat:/table:/none——none+应搏= nobeat/E 自动现形即 retrofit 候选清单；事件驱无搏源(period_s=0)=na 不重复计病（静默≠死，进程活性归 unit_watch 在案） |
| ④反射弧接口 | scope 前缀 `nerve_dead_crit/` | O-69090 反射弧枚举接口位——crit 神经坏死升件行 esc_scope 前缀机读，本票只留接口不建反射 |

## 既有资产继承（不重复建——同器官长细胞）

- `ops.unit_registry`+`unit_watch.sh`+`hunger/unitdrift.go`：systemd
  单元死活/产出鲜度/查件死活三面在案——census 对这些单元的 beat_src
  直接指其产出签名（DEPLOY:心跳/建制机:单态），不重测。
- `fin_employee_registry.last_beat`+roster.BeatLoop：进程内器官心跳
  台账在案——census roster: 源直读，黑户 diff 对照基线。
- feed 面：md_ticks/klines 鲜度闸（ProbeLegCoverage/ProbeKlineStale/
  ProbeFeedStale）在案——census feed 行 beat_src=none+desc 注记覆盖
  归属，na 不重复计病（跨库表不可派生不虚构）。
- escpost.Insert/Observe：升件/观测双档写径唯一 Go 通道（import
  白名单 hunger→escpost 在案）。

## 病种→机制映射

| 病种 | census 呈现 | watchdog 响应 |
|---|---|---|
| A 数据陈腐 | kind=feed/table: 源 stale/cause=A | crit feed→神经坏死升件；noncrit→观测 |
| B 心跳缺席 | unit/organ/producer 源 stale/nobeat/cause=B | 同上分级 |
| C 状态机卡死 | （间接——卡死器官搏动在产但产出死,归各域既有探针；census 管「无搏/静默」面） | — |
| D 结构盲区 | unreg:* 行 cause=D（黑户 diff 现形） | 不响（账载非急症——入册/豁免归处置） |
| E 能力缺失 | beat_src=none+应搏 period_s>0→nobeat/cause=E | noncrit→观测档（件③ retrofit 输入） |

## 首拍实证（测试库三锚全过）

- TestNerveVital：alive/stale-A/stale-B/nobeat-E/nobeat-B/事件驱
  24h 底线/na 六型判读全对。
- TestNerveCensusPulse（真库）：登记册 3 神经+黑户席位→census 落行
  （alive/stale+B/nobeat+E/unreg+D 四 vital 全验）→脉象 crit 升件
  1 行+noncrit 观测 1 行+unreg 不响→二拍幂等（Insert 去重窗+
  观测节流双不重落）。
- go test okxgrid 同款 testutil.Pool+pgstore.Migrate 真库径。

## 非目标合规

不重构既有探针语义（unitdrift/feedstale 等零改动）；不枚举故障
形态（定律一判死路）；不建中央监控大屏（产物=fin_nerve_census 账
行+ops_event 信号行——业主看账页不看过程）。
