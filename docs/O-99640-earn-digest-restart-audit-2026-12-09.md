# O-99640 earn digest重启窗——审计裁定：病灶已愈，本票=陈旧升件重复件

> 2026-12-09 Dev 席审计交付。spec=「按原intake证据根修，不动钱径语义；
> 先审计再施工，验收须生产证据」。审计结论：**原病灶（earn digest
> 内存窗随重启归零→合法部署间隔<1h使 digestEvery=1h 永不冲刷→
> fin_nerve_census funcVital 判 digest 断供>3h→配管 fdead/F 假crit，
> 升件#81273/#80116，census run37/38 实证）已由 O-70990（checkpoint
> 持久化+SIGTERM 冲刷+boot 短窗行三件套）根修并部署在产，且有一次
> 真实重启跨窗生产实证——本票无施工面，系 cto_auto 对未闭合 desk
> 病历的陈旧重复升件。**

## 一、原 intake 证据链考古

| 环节 | 实证 |
|---|---|
| desk 工单 | `ops_ticket_desk` id=**81410**，filed 2026-12-08 03:53:51Z，closed=f/claimed=f/workable=t/dispatchable=t（至审计时未闭合） |
| intake 升件 | `ops_cto_intake` source=desk target_id=81410 dedupe_key=`desk:81410` class=desk scope=esc:81273 first_seen=2026-12-08 03:53:51Z hits=1 state=promoted triage=cto_auto prio=2 |
| 原始升件 | #81273（配管未坏死判词+工单立案）/#80116，scope=nerve_dead_crit/20261208 |
| 施工票 | **O-70990**「earn digest跨重启checkpoint净补丁回收」——commit `9d58b1804`（2026-12-09 13:06），landpipe 落 master `340a75b43`/`ba01a7a53`（16:22-16:31Z） |
| 部署实证 | o-core 现镜像 `o-core:491e049c6227`（StartedAt=2026-12-09T20:27:11Z，Up 3h healthy）——含 O-70990 全部码面 |

**重复件成因**：desk 81410 票行 closed=f（O-70990 施工于纪元3收口链
成形前，desk 面无闭合 act）→ intake desk lane 持续上浮 → cto_auto
2026-12-09 22:05 批分诊（ops_event #100168/#100193「分诊 desk:81410
cto_auto」）promote → O-99640。**病灶本体早已根修，重复的是「未闭合
病历」非「未修缺陷」**——与同批 O-99630（desk:81072↔O-70560）同型。

## 二、修法候选对照（desk 81410 note 原文）

| 候选 | 处置 | 实证 |
|---|---|---|
| ①digest窗持久化/跨重启恢复 | **已落** | `internal/earn/digest_checkpoint.go`：`fin_econ_digest_state`（organ,ticket,state jsonb,updated_at）upsert；`dgCheckpoint` 每 30s（dgCpAt 闸）+flush 双写点；`dgRestore` boot 单次恢复全窗（start/beats/moves/attempts/skips/idle/fund/thr） |
| ②SIGTERM/shutdown冲刷+boot短窗行 | **已落** | `worker.go` Run `defer w.dgFlush(context.Background())`——ctx 取消（SIGINT/SIGTERM 经 main.go signal.NotifyContext）优雅退出末拍冲刷+checkpoint；`dgBootFlush=!dgRestore(ctx)`——无 checkpoint/首启径首拍即冲刷产短窗行 |
| ③仅部署窗抑报 | 被否（原案已否——掩真死绑部署节奏） | 未采用，正确 |

## 三、生产证据（2026-12-09 23:0xZ 实测）

| 验收锚 | 实测值 | 判定 |
|---|---|---|
| checkpoint 表活性 | `fin_econ_digest_state` earn/earn_sweep：win_start=22:39:47Z beats=779 updated_at=23:02:34Z（拍内新鲜，30s 闸在刷） | ✅ 在写 |
| digest 行 hourly 节奏 | earn_sweep 量表行 17:39/18:39/19:39/20:39/21:39/22:39 连续整点窗，window_s=3600/3601/3602，verdict∈{warrant,action} 全活性集 | ✅ 断供消 |
| **跨重启实证（铁证）** | o-core StartedAt=20:27:11Z；20:39:46 行 window_s=**3601**——窗起点≈19:39 早于重启时刻，跨 20:27 重启保相续窗冲刷。无 checkpoint 则新窗 start≈20:27，20:39 时 window_s≈720s 且 due=false 不落行——**行在即恢复实证** | ✅ 病灶面消 |
| census 判读复活 | `fin_nerve_census` 配管列 run92-99（12-09 12:30→20:27）vital=alive crit=t 全绿；run99@20:27:21=重启后 10s 拍仍 alive | ✅ 假crit停 |
| 真死信号保留 | census funcVital 契约未动：digest 末行>3h→F、verdict=starved/未知→F、缺席→F（nervecensus_func.go funcDigestStale=3h+funcAliveVerdicts 三活判词集） | ✅ 不掩真死 |
| beats 量级 | 窗内 beats 1874-3608（事件驱动扫描 ev_account/ev_position，拍距随 venue 推送密度浮动）——量级正常非异常 | ✅ |

## 四、验收条款对照（desk 81410 原文）

| 验收 | 覆盖 |
|---|---|
| 桩测重启<1h后census不因digest陈判fdead | earn 侧 `digest_test.go` checkpoint 往返锚（窗 start/beats/skips/attempts 跨 Worker 实例恢复）+census 侧 `nervepulse_test.go` digest 判词驱动四案（缺席/starved→fdead、>3h 陈旧→fdead、契约破→F、action→alive）；生产面=§三跨重启实证 | ✅ |
| 连续运行digest断供>3h仍升件 | `funcDigestStale=3h` 判据原样在码+nervepulse_test ②案（4h 陈旧行→fdead）——digest 停供时 beats 停→flush 停→行陈→F 链未断 | ✅ |
| check_all绿戳 | O-70990 经 landpipe 正常链（merge 前置 check_all 戳在案） | ✅ |

## 五、残余观察项（非本票施工面，留档移交）

1. **dgRestore 无 TTL**：停机>1h 后重启恢复陈旧窗→首拍 due 立即冲刷，
   行 window_s 含停机段虚高（如 10800s）。census 只读新鲜度+verdict
   不受影响；beats 为实计。属语义可再精修项（可加 updated_at 时效闸
   把陈旧窗判首启径），非缺陷——当前行为=停机后第一时间补一行
   「跨停机聚合判词」，信息量真实。
2. **shutdown flush 重置窗相**：defer dgFlush 后 checkpoint 存的是
   新窗（start≈关机时刻），重启后窗相移位——最坏 digest 行间隔
   ≈1h+ε，远低于 census 3h 阈，无假死窗。安全。
3. **desk 81410 未闭合病历权属**：与 O-99630 desk:81072 同型——desk
   关闭需「施工收口/落地/结案」act 或 CTO 分诊 consumed 标记，补记
   属簿记裁决非施工席权限，请 CTO/Land 裁定销账径，否则 cto_auto
   将继续把已愈病灶重复升件（同批 promoted 另有 #98028=config:evidence
   →∅ 孤儿对=O-99620 修复面，部署后自闭）。

## 六、裁定

- **不施工**：原始 intake 证据（重启归零假crit）已由 O-70990 根修+
  部署+一次真实重启跨窗生产实证，本票验收面=生产证据达成，无码面/
  迁移面可动。
- **建议处置**：本票按「审计裁定=病灶已愈·重复升件」收口；desk 81410
  销账+cto_auto 陈旧 promoted 清账归 CTO/Land 权属面。
