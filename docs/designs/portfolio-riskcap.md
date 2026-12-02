# 组合级风险帽 canonical（O-54610 波次二 B3）

> 性质：度量层+shadow 先行——**零行为变更**。超帽=量表记账位，
> 不触发减仓/告警外动作（告警面=ops_event 量表行层级）。
> 方法锚：Vince《The Mathematics of Money Management》组合层
> 口径（策略评估与仓位 skill ③④节）；相关性输入=**日权益变动
> HPR 序列**（skill 硬纪律——禁价格口径，拿不准往高调=高估
> 相关推向 f 曲线峰左安全侧）。

## 0. 动机——现实驱动非理论

现役组合集中度实证（工单 spec 2026-12-03 + 本件实测复核
2026-12-02）：TRX 质押敞口 ~$42.3K（145,843 TRX staked for
SR votes + 614 TRX liquid）——**系统 canonical NAV
（md_equity_curve ccy='NAV'，本金总额线同源）= $12,069**，
TRX 毛敞口/NAV ≈ **352%**（spec 估 NAV≈$120K→35% 之说在机读
源不可复现——本金总额红线读面=同一 NAV 曲线，本件如实按
canonical 口径计，分母覆盖缺口见 §5）。BTC 网格三台同标的
叠加、XM/CFD 面正在展开、多 venue 多币种局面成形——组合层
风险语言缺失，单族 sizing（B1/B2）解决不了「加总起来是
什么」的问题。

## 1. 四维度机读定义

度量引擎=`internal/portfolio/portcap`（纯函数）+
`cmd/core/riskcap_{beat,book,series,note}.go`（慢拍 DB 读面）。
全阈值/名单=config 键 `riskcap.*`（dmwrite 双册登记，热读
app_config）；包内零判据字面量零名单字面量（禁硬编码
venue/币种枚举——业主令，扫表驱动）。

### 1.1 venue 集中度（venue 失效情景）

- **读数**：`gross_usd(venue)/NAV`——单 venue **毛占用资本**
  （持仓名义+网格投入+保证金占用+质押敞口全额加总）。
- **失效情景口径**：venue 失效（平台跑路/封户/提币冻结）的
  最大可信损失≈该 venue **全部占用资本**——不用净额方向
  敞口（净额会把多空腿互抵后低估失效损失；保守向=毛口径）。
- **帽**：`riskcap.venue.max_pct`（初值 0.60）。
  超帽=记账位 `ven=<v> …,over`。

### 1.2 币种集中度（净方向敞口+流动性折扣）

- **读数**：`eff_usd(coin)/NAV`，其中
  `eff = |Σ_venue net_usd| + locked_usd × riskcap.coin.lock_premium`
  - `net_usd`=带符号净方向敞口（+多/−空）——**跨 venue 合并
    相抵后净额对帽**（同币种 okx 多+mt5 空相抵不重复计）；
    方向不可测单元（网格库存偏置未测）计 `unm=` 如实单列
    不入净额，不虚构方向。
  - `locked_usd`=净敞口中流动性锁定部分；`lock_premium`
    （初值 0.50）=锁仓风险权重溢价——**unfreeze 期间敞口
    不可减**（TRX 质押 14 天 unbonding），按更高权重计=保守向
    （skill「拿不准往高调」：高估敞口=安全侧）。premium=0
    退化 |net| 口径。
- **稳定币=计价本位**：USDT/USDC/USD 等（名单
  `riskcap.tax.stable`）不出帽对照（净额≈NAV 本位非风险敞口），
  文面标 `,stable` 如实列出。
- **帽**：`riskcap.coin.max_pct`（初值 0.40）。
  TRX 首例（canonical NAV=$12,069 实测）：净 ~$42.4K/12.1K
  ≈352% 毛口径；锁仓全额×0.5 溢价→eff≈63.6K/12.1K≈**527%**
  ——超帽记账位如实浮出（shadow 期只记录，减仓归业主/裁定
  链）。**分母偏差方向注**：TRX 质押本金不在 ledger NAV 内
  （链上钱包非 fin_cashflow 账），分子含分母不含→比值向上
  偏；若业主确认总盘 ~$120K 则真值≈35%/53%——两读数并存
  如实记，canonical 分母不换（与本金总额线同源纪律）。

### 1.3 保证金占用率（Vince U 组合层）

- **读数**：`U = Σ margin_used_usd / Σ account_equity_usd`
  ——组合保证金占用/权益（Vince U(8.08) 思想组合层应用：
  不触发初始追加保证金约束下的占用界）。数据源=
  `fin_cmc_account_summary`（total_equity_used_in_margin/
  total_account_value，逐账户最新帧）；**OKX 保证金占用无
  持久化读面→该维账户集=cmc 户**，缺源如实标 insufficient
  不虚构。
- **帽**：`riskcap.margin.max_u`（初值 0.50）。
  stale 账户（fetched_at 超 `riskcap.cmc_stale_minutes`）
  剔除出 U 计算计 `stale=`。

### 1.4 相关性集群（日权益变动 HPR——禁价格口径）

- **输入**：组件级**日权益变动 HPR** 序列——`hpr_d =
  equity_d/equity_{d-1} − 1`，仅相邻历日配对（缺日断链
  不跨 gap 虚构单日收益）。组件=launched 网格 bot∪cmc
  账户∪okx 簿聚合∪trx 质押（扫表驱动）。
- **口径纪律**：权益变动 HPR 非价格收益——网格 bot 权益
  =investment+total_pnl 日末快照差分；cmc 账户=
  total_account_value 日序列；okx 簿=md_equity_curve
  venue=okx ccy=USDT 日末（hypertable time_bucket+last()）；
  trx 质押=静态数量×日 TRX 收盘（**mark 口径如实注**——
  无交易权益变动=盯市价变，属权益变动的退化形非价格相关
  分析）。
- **簇分类**（`riskcap.tax.*` 名单注入）：CFD venue→
  `tradfi_cfd`；BTC 系（tax.btc）→`btc`；稳定币系→`stable`；
  余各 alt 独立 `coin_<COIN>` 簇（禁假聚合）。
- **判定**：组件对两两 Pearson（日期交集对齐）；重叠日数
  <`riskcap.corr.min_obs`（初值 10）→`Enough=false`、
  **Rho=NaN 不编造系数**；相关性维全不足→`insuff=corr`。
- **用途**：组合相关性输入——高估相关=安全侧（skill 硬
  纪律）；本维 shadow 只产读数，f 分数消费归后续 sizing
  件（B1/B2 已落地对拍）。

## 2. 与现行硬线的关系（注明不越权）

| 硬线 | 位置 | 本件关系 |
|---|---|---|
| CEX 单 venue ≤35% | `risk.max_venue_pct`=0.35（`internal/risk/check.go` 下单闸） | **不动**——那是单笔/下单面敞口闸；本件 venue 维=组合层失效情景毛敞口读数，帽 0.60 独立 config，两轴并存如实记 |
| CFD ≥25% 权益线 | CFD 面既有权益约束（lifecycle/guard 链） | **不动**——本件 margin 维只度量 cmc 户 U 占用不改线 |
| 本金总额红线 | 业主令 2026-11-11⑥ | 本件零钱径——纯度量 |

## 3. 数据面与 fail-closed

- **NAV**：`md_equity_curve ccy='NAV'` 最新帧——缺席/读败
  →全帧让位（不落量表，expect_esc 断供登记兜底）。
- **敞口五源**（扫表驱动）：`fin_position`(state<>'closed')
  ∪`fin_bot_order`(launched 最新快照)∪`fin_holding`∪
  `fin_cmc_positions`(每户最新抓取批)∪`fin_trx_account`
  (最新快照)+TRX 价 `md_klines`。单源读败→跳过该源+
  `insuff=cell:<源>` 记名（部分报告优于全帧让位）。
- **stale 语义**：cmc 批次>180min、bot 快照>24h、trx 账户
  >2h、holding.stale 列→剔除出帽对照计 `stale=`——断供期
  如实标注不虚构敞口。
- **折算纪律**：holding 币种无价→跳过不虚构（notional
  优先；稳定币 amount≈USD 本位）；cmc 名义=|qty|×评估价
  中值，无评估价跳过；方向词表外→NetUSD=NaN→UnmeasUSD。

## 4. shadow 输出契约

- 量表 `ticket='portfolio_riskcap'`，拍距
  `riskcap.beat_minutes`（初值 30min，15-60min 域），
  gaugeDue 指纹同纹抑闸（读数变=纹变自报）。
- 文面机读：`v=<fp> nav=<usd> over=<n> | ven=<v> g=<> p=<>
  [,over][,stale=N] | cny=<coin>[<cluster>] net=<> lck=<>
  unm=<> eff=<> p=<>[,over][,stable] | mgn u=<> eq=<> used=<>
  n=<> stale=<>[,over] | cor ok=<n> bad=<n> <pair>=<rho>… |
  insuff=<csv>`。
- **over=N=超帽维度计数**——记账位非动作；减仓/告警升级
  归后续裁定链（本件零闸接零执行，编译期结构保证：
  Report 无任何动作方法）。

## 5. 首算画像（shadow 实然——部署后首拍为准）

实测输入（2026-12-02 12:5xZ 生产直查）：NAV=$12,069.22；
TRX=614.49 liquid + 145,843.00 staked（tron_power）×$0.2899
≈$42,467 总敞口；cmc 户 equity=$10,511.73/used=$73.22
（U≈0.007）；cmc 最新批=1 仓 X-AFQUL Sell ~$733；okx 簿
positions 5×$50 + bots 3×$100 + holdings 稳定币 ~$6.3K。

预判四维读数：**ven** tron g=$42.5K p=352% **over**（cap
0.60）｜okx g≈$6.9K p≈57% 帽下沿｜cmc p≈6%；**cny** TRX
net=$42.5K lck=$42.3K eff=$63.6K p=527% **over**（cap 0.40，
稳定币 USDT ~$6.3K 列 stable 不入帽）｜BTC net=0 unm=$300
（方向不可测如实列）｜DATA/MET/WOO/CORE 各 net=−$50；
**mgn** U≈0.007 帽下；**cor** okx 簿日 HPR×bot 快照×cmc
账户序列两两 Pearson（min_obs=10 裁定）。

**分母覆盖缺口如实记**：canonical NAV（$12.1K）不含链上
TRX 质押本金——若业主确认总盘 ~$120K（spec 口径），TRX
真值≈35%毛/53%eff；本件按 canonical 分母计得 352%/527%，
两读数并存于量表+本文，分母语义归后续票（零行为变更
边界内不换源）。insuff 预期：cmc_pos/trx 新鲜不缺；
cor 维视序列深度定 Enough。
