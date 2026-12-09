# O-99650 live_drought 拒因/工程断点拆因（分析票）

- 票：O-99650（P1 分析票——live_switch=on 下 eval7d=提案648/拒118 拒因拆因）
- 取证时点：2026-12-09 ~22:20 UTC（生产 PG 实读，非日志转述）
- 上游升件：ops_event #97359（探测席 live_drought 升件 2026-12-09 01:07）
- 禁线遵守：全程只读，零配置/零仓位/零判据改动

## 结论先行

**648 个 eval proposed 不是瓶颈，拒因谱全为真统计/结构否决，零工程断点；
断流主因=live→retired 真交易死亡率（41/30d）持续高于 probe→live 毕业率
（7/30d）的均衡态，非管道断。** 发现一处真工程断点候选：
**dead_signature 永久抑制吃不死上游——非 onset 族 eval 臂无抑制反馈，
paper_ttl/armed_ttl 未证伪尸（net 由结构性 entry_est 费主导恒负）被计入
死签，~1054 提案/7d 产-毁搅拌**（详见 §4-D1）。另有一项授权面裁定项
（dcd_put binance 名单外 446/7d，§4-D3，归业主/COS 非工程）。

断流已在取证途中自解：OKB-USDT-SWAP funding-hedge #288755 于 12-09 21:34
probe→live（收租轨实证径），live 在册=1；3 个 dir fasttrack probe
（PIPPIN/AEON/HUMA）今日 17:04 开真仓在飞。live_drought 探针下拍应自静默。

## 1. 拒因谱逐类定性（eval 层 118/7d——全真否决）

| 拒因 | 量(7d) | 模板 | 判据出处 | 定性 |
|---|---|---|---|---|
| z_weak | 82 | dir_perp_mom 53 + mt5_dir_mom 29 | `|z|<z_entry=1.5`（动量 z 分低于入场阈，dirmom/run.go:257） | **真统计否决**——信号强度不足是判据本职 |
| band_blown | 12 | grid_spot | 价破网格带结构死因（gridfit/eval.go:89、gridcfd/eval.go:99） | **真结构否决**——带外=策略几何失效 |
| dist_thin | 2 | dcd_put | 行权价距现货 DistPct<min_dist_pct=8%（dcd/eval.go:95） | **真结构否决**——贴现货产品无波动率可收 |
| no_breakout | 5 | perp-trend-daily | 突破未成立 | 真否决 |
| net_thin / net_apr<阈 | 7 | 各族 | 净 APR 不达标 | 真经济否决 |

注：升件卡记 dist_thin×5 系 01:07 窗口快照；本次 22:20 实读窗=2（窗滑动+上游
去重口径差，量级一致不影响定性）。

## 2. 648 proposed 的真实去向（eval→proposal→strategy 三段漏斗）

`fin_opp_eval` 7d proposed=572（窗滑动，升件时=648）分布：

| 模板 | proposed/7d | 去向 | 定性 |
|---|---|---|---|
| dcd_put | 446 | **全部 binance_exec_template_off**——binance 面产品、业主钦定自动申购名单 `research.binance_dci.exec_templates` 缺省仅 dcd_call（O-52778 授权范围外不消费，eval_persist.go:36-48,82-84） | **授权面裁定项，非工程断点**（§4-D3） |
| dcd_call | 9 | binance_exec_direct——评估卡即提案载体直进执行件 | 在执行 |
| mt5_dir_mom | 61 | fin_proposal→fasttrack probe（live 单腿形在册）或 paper 对照簿 | 正常流 |
| dir_perp_mom | 33 | 同上 | 正常流 |
| grid_spot | 20 | fin_proposal→paper（网格记账面） | 正常流 |
| perp-trend-daily/stake-carry/funding-hedge | 8 | fin_proposal | 正常流 |

`fin_proposal` 7d 新建 ~1260 行，终态：fin_retired 1260（dead_signature
1054 / armed_ttl_expired 201 / eval_rejected 5）、fin_armed 1、
fin_proposed 0——提案队列零淤积，消费面运转正常。

## 3. 漏斗断点定位（paper→probe→live）

30d 迁移矩阵：proposed→paper 896 / proposed→probe 26（fasttrack）/
paper→probe 42 / paper→retired 824 / probe→live **7** / probe→retired 69 /
live→retired 41。

逐闸核验（paper.go promote 全链）：

- **演习闸（execDrillPass）**：健康。fin_exec_drill 14d pass=170/fail=28；
  fail 多为 kill_switch/death_gradient 环境闸拒（#288659 实证两连 fail 后
  12:10 pass——O-97417 fail 冷却重钻机制在案生效）。当前 5 个 probe 中
  4 个已有 pass 凭据；stake-carry 不在 Drillable 域（excell.Drillable 单源）。
- **观察窗（confGate）**：dir 族需 kind='pnl' 收入流 N≥5+LB>0+游程检验。
  pnl 摊提节拍 `lifecycle.pnl_mark_min` 未设=默认 240min（dirpaper.go:22
  钦定可调 60min）→ **dir probe→live 物理下限≈20h**——设计内观察成本，
  非断点。3 个新 probe（17:04 入）预计 ~13:00 后满样。
- **判据闸（entryCondition/confGate/形态闸/armed_ttl）**：全真判据；
  probe 死因谱=dd_30d×5/dir_signal_flip×3/funding_flip×3/stop_loss×2/
  take_profit×2/armed_ttl×若干/max_hold——**全为真仓交易结果死亡，
  零闸误拦**。
- **paper 层**：dir_perp_mom/mt5_dir_mom/perp-trend-daily paper=对照簿
  只记账永不晋升（O-52777 spec-10/11 设计——onset 族真钱径只走
  fasttrack probe，max_open=3 槽+信号龄≤1bar 新鲜律）。其
  dir_signal_flip×516/paper_ttl_expired×241 退役=对照簿自然周转+真信号
  衰减，非断流。
- **live 层**：live→retired 41/30d 全为真交易死亡（dd_30d/funding_flip/
  venue 实证不存在等）——**断流均衡=死亡率>毕业率**，属策略 edge 未证实
  的统计现实，非管道工程断点。

## 4. 根因候选与可修工程断点

### D1（真工程断点候选——建议立修复票）：dead_signature 永久抑制的
### 「未证伪尸」污染 + 上游零反馈搅拌

机制（lessongate.go）：非 onsetEntryTmpl 族（stake-carry/funding-hedge/
grid_spot/dcd_*）同 (template,inst,direction) 同 reason 尸组 n≥1 且
net<0 → 新提案 fin_retired(dead_signature) 永久生效；eval 臂写侧只查
open 提案/策略/黑名单（dirmom persist.go:114-124、dcd eval_persist.go:99-107），
**不感知 dead_signature 抑制**→每拍重提案→再被杀。

7d 实证分布（fin_proposal.retire_reason='dead_signature'）：

| inst | 族 | 7d 被杀 | 尸证据 | 定性 |
|---|---|---|---|---|
| okx:TRX | stake-carry | 518 | 2×paper_ttl_expired，realized=0，paper_net=-0.28（7d 观察窗未毕业，非交易亏损） | **未证伪尸当亏损尸** |
| VVV-USDT-SWAP | funding-hedge | 393 | armed_ttl_expired，**realized=-24.44** | 真亏尸——抑制正当 |
| STRK/NEAR/VINE/RAY/INJ/PROS | grid_spot | ~160 | paper_ttl_expired，realized=0，paper_net=-0.0947（**三 inst 完全同值**=entry_est 结构性摩擦费 chargePaperFriction，非市况亏损） | **结构性微负当亏损尸** |

断点二层：
- a) `deadSignature`（lessongate.go:58-81）reason 分组无白名单——
  paper_ttl_expired/armed_ttl_expired 系「观察窗耗尽/未开火」结局，
  其 net 符号由 entry_est 费+未证伪 PnL 主导，**结构性偏负**——
  凡 7d 内未毕业的 inst 都在积累「亏损尸」，永久黑名单化。
  对照组：VVV 案 realized=-24.44 真金白银亏=抑制语义正当——
  修法应区分「真损尸」（realized<0 实亏）与「未证尸」（realized=0
  ∧仅 paper 账微负），而非整族放行。
- b) 上游零反馈：eval 臂不读 dead_signature 判据→同签提案无限重生
  （okx:TRX ~74 拍/日）。1054/7d 产-毁对 = ops_event「教训消费」审计行
  +fin_proposal 行的纯噪声成本，且把「该 inst 值得再试吗」的裁量
  错误地沉淀成永久机械抑制——O-38942 本意是「同签同因复死率 94% 抑制」，
  但 paper_ttl 尸不携带「复死」证据（策略根本没进场交易过）。

可修向（供立项参考，非本票施工范围）：
1. deadSignature 增判据——仅 realized_usd<0 的尸组计死签
   （paper-only 微负不算「亏」）；或 reason 白名单限真损类
   （dir_stop_loss/dir_signal_flip/dd_30d 等实盘/实账死法）。
2. eval 侧抑制感知——writeEval open 闸并入「同键 dead_signature 在册」
   查询，命中则不再起草（从源头消 churn，审计行量骤减）。
3. dead_signature 加尸龄/复核窗——verdicted 尸超 N 日无新增同签尸
   自动降权（防一次噪声永久封 inst）。

### D2（轻度搅拌，同族）：armed_ttl_expired 提案 ×201/7d

armed>4h（lifecycle.armed_ttl_h=4）未被 admit 闸放行（freshness/legset
形不符/shapeGate/riskcap 拦）→TTL 退役→eval 下拍重提。量小、语义自洽
（armed TTL 本职=释放额度），与 D1 同根（上游无闸感知）但危害低一个量级。

### D3（授权面裁定项——归业主/COS，非工程断点）

dcd_put eval proposed 446/7d 全部 binance_exec_template_off：
O-52778 业主钦定自动申购名单缺省仅 ["dcd_call"]（BTC-C 看涨）。
PUT 申购超裁范围零放行是**授权边界正确执行**。若业主/COS 认为 PUT 也应
自动申购，须扩 `research.binance_dci.exec_templates`——授权面变更，
工程侧无权自决，提请裁定。

### D4（否定项——核查后排除的疑似断点）

- 演习闸：pass 率健康，fail 均环境性且有冷却重钻——非断点。
- armed_ttl_h=4：probe 策略活动锚含 position/execution/drill/eval_reject
  五源（retire.go:80-87），有仓 probe 不受 TTL 误杀——设计正确。
- live_switch=on 在案（app_config 实读 true）；委员会闸非断点。
- paper_ttl_h=168h(7d) 未配键走缺省——与毕业观测窗设计一致，非断点。
- okxgrid.live_switch=true、gate.kill.* 全 false——venue 侧闸无拦。

## 5. 是否需 COS/业主

- **D1 dead_signature 断点**：工程域可修（判据收窄/上游感知），但改动
  涉及「抑制语义边界」——建议 CTO 立修复票走正常 spec 径，修前需复审
  确认 VVV 类真亏尸仍被抑（回归锚）。
- **D3 dcd_put 授权**：须业主/COS 裁定——扩 exec_templates=扩大自动
  申购授权面，超工程权限。
- 断流本身：已随 OKB live+3 probe 开仓自解，无需干预。

## 6. 证据索引（全部生产实读可复算）

- 升件卡：ops_event #97359（01:07）/#80711（12-08 同型）
- eval 判词：`fin_opp_eval verdict/reason/template` 7d 窗聚合
- 提案流：`fin_proposal state/retire_reason` 7d；dead_signature 明细
  按 inst 分组（§4-D1 表）
- 尸证：`fin_econ_lesson kind='retire_postmortem' status='verdicted'`
  numbers->>reason/realized_usd/paper_net_usd/age_days
- 漏斗：`fin_strategy_transition` 30d from/to 矩阵+reason 谱
- 凭据：`fin_exec_drill` 14d verdict 分布+当前 probe 策略行
- 配置：app_config invest.lifecycle.*/probe.fasttrack_*/
  research.dirmom.*/lifecycle.armed_ttl_h 实读值（§3 引用）
- 代码锚：livedrought.go（探针卡）、paper.go:74-278（晋升双段）、
  gradgate.go（confGate/entryCondition）、execdrill.go+drillfeed.go
  （演习闸+产线）、lessongate.go（deadSig）、fasttrack.go（直通）、
  dirpaper.go（pnl 摊提节拍）、dcd/eval_persist.go（binance 分流）
