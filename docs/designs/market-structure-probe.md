# 市场结构探针 canonical——市场外部世界事件感知（O-60730）

状态：施工定稿（2026-12-04——业主令 2026-12-03③「这么大的异动 O 没有发现？静默中？」）。

## 0. 事实现状与根因（协议取证在案）

- **病灶**：BTC 2026-12-02 单日 −9.7%（md_klines 实棒 `2026-12-02 16:00Z`：o=59671.8 l=50810.2 c=54644.3 vol_ccy=411863 BTC≈$22B）、量能 4-9×、一个月箱体击穿——25h 窗口 ops_event 升件面**零市场异动信号**（部署 23/回收 8/派发 6 全为内务噪音）。
- **根因**：感知层内视错位——探针全朝内（部署/账本/流鲜度/派发），对市场外部世界零事件探针；唯一对外分析件 regime digest=周期批处理只读已收盘日线，崩盘棒未收盘时结构性盲。
- **既有面盘点**（取证结论，禁重建）：
  - `internal/research/sigdist`——桥面蒸馏 md_signal 三族（basis_ann/funding_view/depth5，60s 拍，写 md_signal 状态表非事件）；
  - `hunger` 探针群——内部活性巡检（klinestale=md_klines 死闸），挂 hungertick **6h 拍——对盘中事件太慢（异拍距，禁挂此槽）**；
  - `cmd/core escLoop`——**60s 拍升件探群**（feedEscCheck/deployEscCheck/…××EscCheck 同槽），升件写径 `escpost.Insert`（票抑+去重+探测席 INSERT）；
  - `md_klines`（fin 链镜像，bar 仅 `1D`：729 品种 74,665 行自 2026-08——全宇宙日线已采，边际零成本）；`md_tick_scan`（T-0401 粗扫层最新行表——REST tickers 60s 全谱 last/bid/ask，PK(venue,inst_id) 单行最新态）；
  - 持仓品种真源：`fin_position.inst_id`（state<>'closed'）+`fin_bot_order.inst_id`（state='launched'）；
  - valence 机制：`ops_esc_valence` 表 esc_key=`class`∨`class/scope`（scope 优先），未登记=基线 50。

## 1. 挂载裁定（同拍距同数据面长细胞）

**挂 escLoop 60s 拍新探胞 `mktstructEscCheck`**——同拍距（市场事件须分钟级）、同数据面（fin 链 md_klines+md_tick_scan 镜像零跨域）、同升件写径（escpost.Insert 唯一 Go 径）。纯检测逻辑归 `internal/research/mktstruct` 包（cmd/core 薄挂点）——**非新 resident unit**（escLoop 探胞不注册，三册域=cmd入口/oci单元/定时脚本）。

## 2. 三类事件判据（阈=钦定候选值，出处=本档§4 实证锚）

| 事件 | kind | 判据（实测行出件词表） |
|---|---|---|
| ①区间破位 | `range_break` | 确认 1D 棒 c>max(h,前 20 确认棒)∨c<min(l,前 20) **∧** vol_ccy≥3×median(vol_ccy,20d)——破位宽度=（c−界）/界，量倍=vol_ccy/medVol 随帧 |
| ②急速崩涨 | `rapid_move` | 内存滚动窗（md_tick_scan.last 每拍采样）——1h 腿 \|now/ref−1\|≥4%、4h 腿 \|now/ref−1\|≥7%（OKX 主流品种 1h 4%=极端分位；BTC 12-02 盘中 4h −14% 实证远超阈） |
| ③量能异常 | `vol_spike` | 确认 1D 棒 vol_ccy≥4×median20 **∧** \|c−prevC\|/prevC≥3% |

bar 域裁定=**仅 1D**（md_klines 只此一族——域按取证裁定非拍脑袋）；②用 tick 粗扫层非 klines（盘中棒欠族）。

## 3. 毛刺纪律（全宇宙真假取证在案——32% 品种日成交<10万刀）

- **流动性分层**（median(vol_ccy×c,20d) USD 名义口径）：
  - `tier=A` ≥$10M 主流、`tier=B` $1M-$10M 中层——同阈全扫；
  - `tier=C` <$1M 长尾——**不扫**（spec「不扫或阈极高档」取前者：长尾放量 4×绝对额 20 万刀不配称事件，扫=告警洪水）；
  - **持仓优先豁免**：`fin_position`+`fin_bot_order` 在册品种**无视分层必扫**（O 持有什么就该对什么最敏感——dir_mom 山寨中层仓正属此）。
- **阈=相对自身历史分位**（medVol/medUSD 全为自身 20d 中位——毛刺「放量 4×」=自身噪声被流动性闸+相对阈双闸拦）。

## 4. 阈出处（实证锚）

- ①3×量倍/20d 窗：BTC 12-02 实棒 vol_ccy=411863 vs 前 20d 中位≈4-9×（业主实证区间），3×取候选下限确保破位类全捕；
- ②1h±4%/4h±7%：BTC 12-02 盘中 4h 最深 −14%+；主流币 1h |Δ|≥4% 属极端尾分位（>99%），长尾自适应问题由流动性分层闸承；
- ③4×量倍∧3% 变动：同 12-02 实证（量 4-9×、跌 9.7%）——阈取「显著异动」档非噪声档；
- 分层界 $1M/$10M：业主取证 32% 品种日成交<10万刀——$1M 界把纯毛刺面切出，$10M 界圈主流面。

## 5. 幂等纹与升件契

- **fp 机读纹**=`mkt:<venue>:<inst>:<kind>:<anchor>`——anchor：klines 事件=棒 ts（同棒同事件永一帧）；rapid=UTC 小时桶（同事件同小时桶一帧，跨时续帧如实）。
- **升档可续帧**：fp 携 severity 档 `s<floor(metric/thresh)>`——烈度升档=新 fp=续帧（同档不刷屏）。
- **落行**：`escpost.Insert` seat=探测席 event=升件；esc_class 二档：
  - `market_structure_pos`（持仓面品种——valence 85 种键 fin_0323）；
  - `market_structure`（全宇宙 covered——valence 65）；
  scope=inst；note=`mkts <kind> inst=X dir=<up|down> chg=% volx= bound= anchor= fp=`。
- **水印增量算**：lastBar[inst] 内存水印只扫新确认棒（重启 seed=最新棒−1，fp 对账兜底——同棒不重复帧）；tick 窗入内存滑环 4h（spec 钦定——滑窗不入库，命中才落行）。
- **读败/数据陈=fail-closed**：stats/持仓/bar/tick 任一读败→本拍全让位零事件（禁拿陈旧 bar 出新鲜事件——棒龄校验：棒 ts 距今>36h 不出事件）。

## 5a. 火力纪律分级契约（O-60830——全探针通则，新探针出厂同守）

病灶实证：2026-12-04 上线一日 58+ 升件占待决队列 85%、回积 76 条、认知预算两场烧尽——**探针只管感知灵敏度，不管队列节食=火力失纪律**。契约三件：

- **分级落账**：检测事实全量落 ops_event（fp 幂等不变），但 `event` 分两档——
  - **升件档** `event='升件'`（入 ops_esc_pending 待决）：结构件恒配（range_break/vol_spike——日线级破位+量爆确认，稀有硬事件）；rapid_move 类仅**崩盘级**配升件——非持仓 sev≥2（双阈破位：1h≥8%/4h≥14%）、持仓面 sev≥1（涉损阈破即警，保原灵敏度）；
  - **观测档** `event='观测'`（`escpost.Observe`——矩阵外事件直通，永不入待决）：余量全落——信息档事实账保留供复盘/取证，零队列成本；
  - valence 框架本体不动——仅升件档行参与惧值序。
- **幂等冷却**：同 `inst|kind` 升件冷却窗 ≥4h（`escCooldown`），窗内续帧（异 fp 亦然）降观测档如实记——窗外条件仍破=新信息可再升；冷却册内存态（重启失忆由 fp 对账+窗内观测行兜底，不追补升件）。
- **通则化**：凡探针/检测器产 ops_event 帧，必须先答「此帧配占待决队列吗」——配=升件档（须过分级判据+冷却），不配=观测档。新探针（含新闻探针 O-60840）设计 canonical 时本节为出厂必填段。

## 5b. 非持仓待决 TTL（O-78870——时效命题不得永驻队列）

非持仓 `market_structure` 是战术时效命题不是永久待决事实框：dispatcher 拍前
`esccompact.py` 对龄 ≥24h 的逐条升件、类级 `*` digest、旧 `digest_tier_*` 压实行
统一机械归档——汇总落 `event='观测'`/`esc_scope='stale_digest'`（事实保账不占待决），
原升件以 append-only 处置行销闭环。TTL 优先于 tier 压实：陈件不得先被打包成新的
待决 digest 续命。`market_structure_pos` 持仓敞口面不进本径——离钱风险语义不降。

## 6. 容量纪律（余量实拍在案：OCI 盘 29%/138G，PG-md 14G）

- 零新增持久化面：md_klines 增量扫（PK 索引 ts 序）+md_tick_scan 单行态+ops_event fp 对账——**边际零成本**。
- 内存账：tick 环≈700 inst×240 样本×24B≈4MB；stats 缓存 1h 刷新（~45d×729 inst 棒窗~31k 行/时）。
- 每拍读：md_tick_scan 全表（~729 行）+lastBar 增量（≤2 棒/inst）——无全窗重算。

## 7. 与 regime digest 分工

- **digest=周期综合判读**（已收盘日线 regime 判词，慢综件）；
- **probe=事件驱动即时拉哨**（60s 拍，破位/崩涨/量异三类硬事件，升件行面）；
- 判读知识源=`docs/经济经验库/条目/grid-rangbreak-capitulation-inventory.md`（量价 canon——破位+量爆=capitulation 形态判词），probe 只产事实帧不产综合判词。

## 8. 验收判据（票面钦定）

- 回放锚（硬）：2026-12-02 BTC 崩盘窗夹具——range_break+vol_spike 至少两类事件行 fp/数值断言（破位宽度/量倍/变动%）；
- 幂等回归：同窗重扫零重复帧；阴性回归：普通横盘窗零事件（禁过敏）；
- 长尾阴性：tier C 品种等幅异动产零事件；持仓豁免：持仓长尾品种必产；
- rapid 腿：tick 窗注入 ±4%/±7% 曲线→rapid_move 帧；未足窗冷启=静默非假阳性；
- 生产验收：部署后首帧市场结构升件 ops_event 可见；冻结期 cognition 不唤也机械落行（escLoop=机械件非会话件）。
