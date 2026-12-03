# 引擎输入卡 canonical（allocator inputs）

工单 O-54616 波次二 D1——组合层 allocator（D2 shadow）的机器可读输入
canonical。「引擎输入卡」=每族一拍一卡：六维读数×每维 src+quality 四态。
消费归 D2；本卡零决策零闸接（shadow 旁路——只量表不进任何决策点）。

执行面：`internal/portfolio/allocin`（纯函数 Assemble）+
`cmd/core/allocin_{beat,book,note}.go`（量表 ticket=`alloc_inputs`）。
族枚举=`evlSubjects` 同口径三源并集直引（禁第二套枚举）；NAV 头注记
=`rcpNAV` 同源直引（卡内不重复造分母面）；相关性序列=`rcpSeries`
同源直引（portcap HPR 日权益变动口径——禁价格口径）。

## 六维口径表（逐维钦定——代码逐字对拍零偏离）

| # | 维 | 口径 | 源 | quality 标法 |
|---|---|---|---|---|
| ① | 净收益 net | ladder 原生均值直引：strat=MeanR（R/笔，实盘优先 ClosedN>0；无实盘回退纸面日均 ret_day）；bot=日收益均值 ret_day（Σ日pnl÷Σ在册投资聚类均值）；earn=日利息 USD usd_day。**denom_usd=族资本分母逐 unit 钦定见下「净收益分母口径表」** | evladder.Input.Stat | N>0∧denom_usd>0→ok；无样本→insufficient；读败→insufficient；分母缺/非正→insufficient |
| ② | 单位风险 risk | `riskcap.ResolveRUnit` 直引（fam_key→dir_stop+fric→inst_key 解析序，stop/fric=0 只走键源）；RUnitUSD=单位最大可信亏损 USD，ResolveSrc 记解析径 | riskunit 配置键 | strat：rUnit>0→ok，未解→insufficient（估算器在而键缺=数据缺）；bot/earn→unknown（族类无 R_unit 估算器钦定） |
| ③ | 容量 cap | 族可装本金上限 USD=成员标的容量上限（单标的口径——多标的分配归 D2）：cap_usd=max_i(participation×vol24h_i)；paper 期（act=1 全纸）=unknown paper_exempt；earn=unknown（产品帽无采集面钦定）；probe/live strat/bot=vol_participation 估算 | md_klines 1D 已收线棒 | 见下「容量估算式」 |
| ④ | 相关性 corr | 族成员组件 vs 全组件两两 Pearson：成员=launched bot 中同 venue+inst 者（组件键 bot:<id>）；对=member×(all−self) 交集日≥MinCorrObs（`riskcap.corr.min_obs` 同源阈值）计足样本对；MaxAbsRho=max\|ρ\|（保守向高相关）；Cluster=簇标签 | portcap HPR 日序列 | bot：有足对→ok，全对不足→insufficient；strat/earn→unknown（无独立组件钦定） |
| ⑤ | 流动性 liq | 退出时间+成本双读数——逐类钦定见下「流动性类表」 | allocin.liq.* 常量+md_klines/md_tick_scan/fin_bot_order.params | method 空→insufficient；原料缺→insufficient；余→ok |
| ⑥ | 成本 cost | 毛/净双值 USD：strat=纸面窗 30d（gross=Σkind='pnl'，net=Σ(pnl+fee+funding+swap)——famedge 同四类口径）；bot=窗净额（evladder PaperNetUSD=Σ日pnl，venue total_pnl 已含成本→gross 不可拆 NaN）；earn=窗利息合计（无成本层 gross=net，CostUSD=0） | fin_paper_fill/fin_cashflow/evladder | 窗内零样本→insufficient；窗=30d(strat)/90d(bot·earn=evladder window_days) |

## 净收益分母口径表（O-60470 钦定补写）

`denom_usd` 语义=**族资本分母**：`mean × denom` 得 USD 可比边际收益
（ret_day/usd_day→USD/日；R→USD/笔）。D2 边际比较刚需——无真实分母的
ret_day 不可比，0 会被误读为真实零分母（生产首拍病灶在案）。

| unit | denom_usd 钦定口径 |
|---|---|
| ret_day | **样本日 Σ在册资本聚类均值**——与 r_d 序列同批样本日逐日资本和的均值。bot=`fin_bot_equity_snap.investment` 样本日 Σ（逐 bot 当日末快照族内加总，evlBotEvidence 内产）；strat 纸面=`fin_strategy.notional_usd` 在册区间日 Σ（famEdgePaper 内产）。样本日零在册资本→NaN 不可比 |
| R | **1R USD**=`riskcap.ResolveRUnit` 同源解析值（与 ② 单位风险维同一解析调用不重复造）。未解（no_runit）→denom NaN+insufficient，不虚构 |
| usd_day | **1（恒等分母）**——earn 日利息本来就是绝对 USD/日，mean×1=USD/日 直比不改口径 |

- 闸（Assemble 层钦定）：unit 非空（窗内有样本）→`denom_usd>0` 方可
  q=ok；denom NaN/≤0→数值归一 NaN（禁 0 冒充）+quality insufficient。
- 逐日资本和取自**与 r_d 同批样本日**（禁全窗均值充数——首日在册、
  次日基线日不在 r_d 样本内不入分母）。
- NAV/保证金禁冒充族资本分母（O-60470 禁线）——分母只能出自与 mean
  同源的族自身资本证据面。

## 容量估算式（钦定——未进本节前禁出现在卡里）

```
vol24h_i = mean_{近 vol_days 个 confirm=true 1D 棒}(报价额)
报价额   = CASE WHEN inst_id ~ '-(SWAP|PERP)$' THEN vol_ccy × c
                ELSE vol_ccy END            -- USDT 计价闸宇宙
cap_usd  = participation × max_i(vol24h_i)
```

- `vol_ccy` 口径实证钉死（2026-12-02 生产直查）：**SWAP=基础币量**
  （BTC-USDT-SWAP vol_ccy=142090.257=vol×ctVal 精确相等）须 ×收盘折
  USDT；**SPOT=报价币量**（BTC-USDT vol_ccy≈vol×VWAP≈$570M）直取。
- 参数键：`allocin.capacity.participation`（缺省 0.01=日量 1%——
  单票不冲击价的保守界）、`vol_days`（7）、`min_bars`（3）、
  `vol_stale_hours`（72——最新已收线棒超龄=陈）。
- 多标的族取 max=「族容量=最深标的单标的部署上限」；分配权重归 D2。
- venue≠okx 的标的无 klines 源→不计入 max；全族无可评标的→
  insufficient（不虚构）。

## 流动性类表（钦定常量+实测修正）

| 族类 | ExitDays | ExitCostBps | Method |
|---|---|---|---|
| earn_flexible | 0 | 0 | const_exit（活期赎回即时零费钦定） |
| strat（venue⊆{okx}） | 0 | `allocin.liq.strat_exit_bps`（缺省 10） | const_exit（市价平仓=taker 费+半价差） |
| strat（venue⊆CFD 集{mt5,mt5xokx,cmc}） | 0 | `allocin.liq.cfd_exit_bps`（缺省 15） | const_exit |
| strat（混合 venue） | 0 | max(各 venue 档) | const_exit（保守向） |
| bot 网格 | 见下式 | `allocin.liq.grid_exit_bps`（缺省 20） | grid_span |
| trx_stake（预留类） | 14 | — | const_exit（当前枚举无此族类——fin_trx_account 非 evlSubjects 成员；值备 D2 扩枚举启用） |

**grid_span 估算式（钦定）**：

```
σ_d    = median_{近 grid_sigma_days(14) 个已收线 1D 棒} |ln(c_i/c_{i-1})|
px     = md_tick_scan.last 优先；缺→md_klines 最新棒收盘（形成中亦可）
edge   = px∈[minPx,maxPx] 内时 min(ln(px/minPx), ln(maxPx/px))；
         px 出界=网格已触发退出 → ExitDays=0
ExitDays = edge / σ_d        -- 价格走到最近带缘的期望日数（网格强平
                              -- 绑定约束=出界日，非逐层成交日）
```

- 原料：`fin_bot_order.params`（minPx/maxPx——gridNum 不入退出时间式）；
  params/px/σ_d 任一缺→insufficient 不虚构。
- σ_d<3 个有效日差→insufficient。

## quality 四态判定矩阵（钦定）

| 态 | 语义 |
|---|---|
| ok | 源在案新鲜、口径已应用、有正读数 |
| unknown | 族类无此维估算器（钦定豁免：paper 期容量、bot/earn 单位风险、strat/earn 相关性、earn 产品容量） |
| insufficient | 源在但样本/读数不足（含评估未跑、零窗样本、原料缺） |
| stale | 源在但超鲜度窗（vol24h 最新棒超 `vol_stale_hours`） |

**NaN 纪律**：数值缺席=NaN 不填 0——0 会被误读为「零容量/零净额」
实值。卡的存在性不依赖数据完整性：族枚举在册即出卡，缺维标 quality。

## 禁线（钦定）

- 只量表不进任何决策点——D1 纯输入装配，消费归 D2 shadow allocator。
- 容量/流动性数值虚构永禁——无据=unknown/insufficient 标缺；估算式
  未进本 canonical 禁出现在卡里。
- NAV 面重造禁——`rcpNAV` 同源直引；族枚举第二套禁——`evlSubjects`
  同口径复用（漂移=两卡不符自相矛盾）。
- 全部阈值/常量走 `allocin.*` config 键（app_config 热调免重启）。
