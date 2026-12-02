# CFD 机会面系统普查（O-54599）——XM/Exness MT5 实证研究

> 采集：2026-12-02 ~01:34–01:42 UTC · tools=tmp/cfdsurvey（共享会话 token 只读复挂；
>   EXR 共享 token 已死→ConnectEx 业主授权户重建会话，不回写共享行）
> 户：xmglobal login=110660304 equity=**$1000.00 USD** lev=1:1000（活性实拍）；
>   exness login=3001157 equity=$0.00（活性实拍——户空）
> 数据：params_*.json（SymbolParams+GetQuote 实拉）+ hist_*_D1.csv（~2.5y 658–913 棒）
>   + hist_*_H1.csv（7mo 3652 棒）；XM 12 符 / EXR 8 符，errs=0
> 换算：ann_bps=swap×points×365/mid×10⁴（internal/mt5/swapdialect.go T-0143 钦定式——
>   直拉 USDJPY +47.89bps 与生产 md_signal mt5_swap 行逐位一致，双源互证）
> 禁线遵守：零 mutating RPC、零开仓、零凭据落盘、零生产码改。

## 0. 结构性判决（普查最硬的发现）

**XM 户的「#尾变体=免 swap 可交易 / bare 名=swap 计费但 Disabled 不可交易」二层
结构**（2026-11-26 survey JSON+本票 SymbolParams 双源复核）：

| 变体 | trade_mode | swap_type | 后果 |
|---|---|---|---|
| EURUSD#/USDJPY#/GOLD#/AUDJPY#…（主流 #） | FullAccess | SwapNone(0) | **持仓零隔夜成本**——swap_long/short 字段有值但惰性不计 |
| EURUSD/USDJPY/USDCHF/USDCAD（bare） | **Disabled** | InPoints(1) | swap 字段真值但**该户开不了**——计费面看得到吃不到 |
| exotic #（EURTRY#/USDMXN#/USDZAR#/USDCNH#/USDBRL…） | FullAccess | InPoints(1) | 计费且可交易——唯一的真 swap 面在 exotic |
| BTCUSD#/ETHUSD#（crypto #） | FullAccess | InPoints(1) | 计费巨负（L −1507bps/y S −1005bps/y）——crypto 不豁免 |

**此结构一句话**：XM 给方向/网格/趋势策略「零仓储费库存」=结构利好；同时把
主流对 carry 物理封死——免费版不收不付、收费版不许交易。

生产 `md_signal kind='mt5_swap'`（catalog 臂全谱实拉，2026-12-01 23:00Z 批）
正收益单边全量：多单 USDCHF +208bps/y、USDCAD +54、USDJPY +48、USDCNH +7；
空单 EURTRY# +1526、USDTRY +1088、USDMXN +100、USDZAR +96、USDBRL +65、
EURZAR +64、EURUSD +43、USDKRW +27、USDAED +10（皆 bare/Disabled 或 exotic，
主流 # 对全 0）。

## 1. 族① carry——判：**主对死、exotic 险、EXR 无单**（rank 4）

**收益公式**：carry=单边正 swap 年化 − 趋势漂移损耗 − 点差摩擦 − 尾部干预。

实证全账（ann 生产管线值 vs 2.5y drift 实拉）：

| 对 | 侧 | carry ann | drift 2.5y | 净期望 | 可交易？ |
|---|---|---|---|---|---|
| USDCHF | 多 | +208bps | −2.14%/y | ≈0~+2% | **否（bare Disabled）** |
| USDCAD | 多 | +54bps | +1.76%/y | ~+2.3% | 否 |
| USDJPY | 多 | +48bps | +1.15%/y | +1.6% 毛 | 否 |
| EURUSD | 空 | +43bps | −0.16%/y | +0.6% | 否 |
| USDTRY | 空 | +1088bps | TRY 年贬 ~15–25% | **净负** | 可（# FullAccess）但趋势烧净 |
| USDMXN | 空 | +100bps | MXN 区间震荡 | ~±0 | 可，薄 |
| EXR 全谱 | — | 正侧全 0 | — | 0 | — |

- **方向钉死**（spec 要件，非估算）：XM bare USDJPY **多单收 +2.11pt=+47.9bps/y**、
  空单付 −29.59pt=−671.6bps/y；EXR USDJPYm 多单 **0**、空单 −13.9pt=−315.5bps/y；
  AUDUSD#（免 swap 版）双向 0。XM 加收 80–90% 经纪商差价（真利差 ~3.4%/y 只给 0.48%）。
- **尾部**：USDJPY 实拉最大单日跌 −2.38%（2026-04-30）、−2.37%（2026-07-30）；
  2024-07/08 carry 崩盘 5 周 −9.2%（161.4→146.6）——+0.5%/y 的 carry 对 ~10% 单月
  尾部，期望为负的买卖。
- **毙因**：可交易全集内正 carry 只剩 exotic（TRY/MXN/ZAR/BRL），其趋势损耗史
  吃光利差；主流对正侧全部 Disabled。**族毙不留情**——残留面=USDMXN 空单薄 +100bps，
  不到立项阈值。

## 2. 族②外汇网格——判：**弱-中，AUDUSD# 可小票 paper**（rank 3）

**收益公式**：格利=穿层频次×step−成交成本；库存浮亏=趋势偏离×净仓——swap-free
库存=零仓储（对 crypto 网格资金费出血是结构优势）。

H1 7mo 实拉波动结构（ATR20d×0.5 步距、4 层、名义 $1000/层、成本=点差实拉）：

| 对 | 日波幅% | spread bps | ER48 | 净利(7mo) | 年化 | 期末浮亏 | 判 |
|---|---|---|---|---|---|---|---|
| USDJPY(#) | 0.84 | 1.80 | 0.150 | +1.74~2.95% | +4~7%/y | −7% | 波动优但趋势漂+尾部险 |
| AUDJPY# | 0.99 | 2.44 | 0.159 | +1.40~2.62% | +3~6%/y | −28% | 同上 |
| GOLD# | 1.98 | 0.84 | 0.164 | +3.39~4.63% | +8~12%/y | **−97%** | 趋势市=库存绞肉，毙于漂 |
| GBPUSD# | 0.65 | 0.92 | 0.151 | +1.01~1.45% | +2~4%/y | −18% | 成本最低但幅度薄 |
| AUDUSD# | 0.85 | 2.12 | 0.146 | +0.43~0.85% | +1~2%/y | −35% | 最均值回归（hl=84d） |
| EURUSD | 0.63 | 1.84 | 0.147 | +0.09~0.39% | +0~1%/y | −31% | 太闷 |
| NZDUSD# | 0.88 | 4.05 | 0.154 | −0.36~+0.25% | ~0 | −37% | 点差吃净，毙 |

- **容量**：$1000 户 4 层×0.01 手 FX=~$4–6.5k 名义 → 1% 不利移=4–6.5% 权益；
  单边漂 −28~−35% 名义即 −$1.1~2.3k>本金。**$1000 档网格要么 2 层×0.01 手（格利
  ~减半）要么毙**——物理约束非策略问题。
- **paper 可验形**：AUDUSD# 对称网格 step=ATR20d×0.7（≈0.11%）、2 层、库存硬上限
  0.02 手、日漂>3σ 停补单——影子簿可机算，7mo 模拟 +2%/y 毛→成本后 ~+1.5%/y。
  **不够立项正收益，只配 paper 观察位**（#54596 子项结论并入此）。
- 与既有族差异：OKX grid_cfd 同构但免 swap 库存=纯优势；相关性与加密网格低。

## 3. 族③黄金趋势——判：**本面最强候选**（rank 1）

**收益公式**：Donchian N 日收破入场/反向 M 日收破出场 × GOLD#（spread 0.84bps
实拉、swap-free 库存零持有成本、ct=100oz/手、0.01 手=$359 名义 → $1000 户可开）。

D1 2.5y 实拉回测（成本=点差 2bps/边+零 swap）：

| 系统 | 交易 | 总收益 | 年化 | 最大回撤 |
|---|---|---|---|---|
| Donchian 20/10 | 22 | +79.0% | +26.4%/y | 16.3% |
| Donchian 60/20 | 7 | +93.5% | +32.8%/y | 14.0% |
| Donchian 40/15 | 12 | +87.7% | +29.9%/y | 14.0% |
| 60/20 若 swap 计费（−706bps 长） | — | — | +30.4%/y | 14.0% |

- **样本诚实面**：分段 2024 +11.6% / **2025 +62.6%** / **2026 YTD −17.1%**
  （4322→3591）——收益集中于 2025 大主升；60/20 系统在当前回撤中早已离场
  转空仓（近期无交易）=回撤内不亏但也不再赚。**regime 依赖是真实的**，
  paper 期必须跨「金价再横盘/阴跌」段验证。
- 反证锚：GOLD vs USDJPY 日收益相关 **−0.25**、vs BTCUSD **+0.22**（n=646）——
  对既有加密族是真分散。
- **probe 提案（另立项）**：GOLD# Donchian 60/20 纸面探针——0.01 手、1:1000
  保证金 ~$3.6/仓、breakout 收破判定、出场 20 日反向收破、**无止损硬线靠
  结构出场**（回测 mdd 14% 在 $1000 户=−$140 可忍）、日级频 → 评估臂
  mt5_dir_mom 谱扩 GOLD# 即纸面可验。**前提=bridge.xmglobal.symbols 馈送**
  （md_klines venue='xmglobal' 仍零行——2026-11-26 survey 判词未变）。
- **歧义留档**：GOLD# 自报 swap_type=0 但 swap 字段非零（L −69.5/S +15.07）且
  mt5-trading canon 有 swap_bps=0.88 实收在案——免 swap 与否需**一夜真仓实测**
  终审（超出本票只读界，probe 票须含该校验步）。若实测计费则年化仍 +30%/y
  （−706bps 摊提后）——结论不翻。

## 4. 族④外汇均值回归——判：**信号分型——RSI(2) 毙 / 布林 z2-fade 弱正**（rank 2）

**收益公式**：回归信号进→均值线出 × 主对 D1（成本=2×点差实拉 bps）。

**口径对拍=两种信号实测不同命**：

- **RSI(2) 极值反向**（<5 多→MA5 平 / >95 空→MA5 平）：10 对全谱
  **−22.9%~−38.1%/y**、mdd 48–71%、85–114 笔/对——日级 RSI2 极值在 FX 主对
  =趋势延续信号非回归信号，**此口径毙**。
- **Bollinger z2-fade**（收破 MA20±2σ 进→回归 MA20 出，同数据复算，
  前研究席 o-research-1796175675 口径逐位复现）：AUDUSD# **win73% +3.4%/y**、
  GBPUSD# win63% **+4.4%/y**、GBPJPY# win73% **+5.5%/y**、NZDUSD# win61%
  **+5.5%/y**、AUDJPY# +2.8%/y、USDJPY +1.3%/y；负侧 EURUSD −2.3%、
  USDCAD −1.9%、USDCHF −2.0%、GOLD# −7.1%（金=趋势体回归做反毙）。
- **证据强度标注**（策略评估与仓位纪律）：N=22~31 笔/对、2.5y 窗——
  B.12 二项置信下界 AUDUSD# P=0.73,N=26 → L≈0.52（仍正但边际）；
  **「弱正·小样本」定性非判据**，paper 期攒 N≥30+ 再复算。
- **结构优势**：AUDUSD#/GBPUSD#/GBPJPY#/NZDUSD# 皆 swap-free 库存——
  回归持仓跨夜零成本（crypto 均值回归族无此面）。
- 判词修订：**族非毙**——RSI 口径毙、z2-fade 口径选品弱正；
  paper 候选=AUDUSD#/GBPJPY#（win 与 ann 双高、点差 2.12/3.0bps 可承）；
  $1000 户 0.01 手/对单笔名义 ~$6.5–9.7k → 仓位纪律=同时对≤1 对。

## 5. 族⑤宏观驱动——判：**毙于数据面**（rank 5）

FRED/ctx 在采面=**DGS2 4.74 / DGS10 4.93**（2026-11-30 最新）、SP500/NASDAQ/
CPI/UNRATE/DHHNGSP + frankfurter-fx 汇率 + ffcal 日历 + cftc-cot——
**无 JPY 利率、无 gold 现货序列**（前席称「数据面已备」=有 FX 汇率与 COT，
但 USDJPY carry-平仓风险所需的日债/BOJ 序列不在）。粗验可做的一半：
DGS10 4.93% 高位+金 $3591 高位=「高实际利率与金同涨」非经典 regime（经典
映射不成立——信号源本身在反常区）；USDJPY 需要 BOJ/日债序列判 carry 平仓
风险而采集面没有。**如实写毙**：当前采集面不足支撑可机算宏观信号；若立项
须先补 JGB10Y+gold spot FRED 序列采集（ctx 五源面加一个 series 的事）。
留存观察点=干预尾部（族①已载实拉值）。

## 6. 族⑥跨 venue 结构差——判：**毙（残差负），但白捡一个对冲件**（rank 2 副产）

实拉 BTCUSD 持仓成本结构：

| venue | 多 | 空 | 点差 |
|---|---|---|---|
| XM BTCUSD# | −1507bps/y | −1005bps/y | 2.5bps |
| EXR BTCUSDm | −818bps/y | **0** | 1.07bps |
| OKX BTC-USDT-SWAP | funding 时变（最新 +8.45bps/8h 快照≈高利率期） | 同 | ~0.1bps |

- 套利残差式：short OKX 收 funding − long CFD 付 swap = 典型 ~+500~1100bps
  funding −818~−1507 swap = **净负**——XM/EXR 多头融资成本系统性吃光 funding，
  spec 预言「大概率没有」证实。
- **副产（非 alpha 是资产）**：EXR `BTCUSDm 空单=0 swap`、`XAUUSDm 空单=0`、
  `EURUSDm/USDJPYm 正侧=0`——**Exness 单边结构=只收不利方向，零成本空头
  对冲腿**。对既有 carry/对冲册是免费的 BTC/黄金空头对冲工具（EXR 户当前
  equity=0，用时须入金——物理前提）。
- 毙因写死：venue 价差（XM mid 59771 vs EXR 59734 vs OKX 60868 不同时点不
  可比）无同步报价面可证稳态残差；成本结构差已单向证负。

## 7. 排序结论（预期净收益 × 证据可验性）

| rank | 族 | 判 | 依据一句话 |
|---|---|---|---|
| 1 | ③黄金趋势 GOLD# | **probe 首选** | 回测 +30%/y、零仓储（SwapNone 实证）、最便宜 spread、与加密 −0.25~+0.22 低相关；regime 依赖+swap 计费终审两前提诚实标注 |
| 2 | ④均值回归 z2-fade | paper 候选 | 选品弱正 +3~5%/y（AUDUSD#/GBPJPY#）、免仓储；小样本 N~30 边置信 |
| 3 | ②外汇网格 | paper 观察位 | JPY 对格利 +4~7%/y 但浮亏结构险、$1000 物理挤 |
| 4 | ⑥结构差副产 | 对冲工具非族 | EXR 零成本 BTC/XAU 空头腿入对冲册资产表 |
| 5 | ①carry | 毙-残 | 主流对正侧全 Disabled；exotic 趋势烧净 |
| 6 | ⑤宏观驱动 | 毙-缺件 | 无 JPY/gold 序列，USDJPY 干预风险信号不可机算 |

**全谱一句话**：XM 面真 edge=「免仓储费的单边资产暴露」（GOLD# 趋势+
AUDUSD#/GBPJPY# 回归）——carry 面被账户结构物理封死、网格面被本金物理挤、
宏观面被采集面毙、套利面被成本差毙。

## 7a. 对拍：本席 vs 前研究席 o-research-1796175675（同票 tk#54599）

前席已交 digest+销票；本席实证对拍后**两处裁定翻案**：

| 点 | 前席判 | 本席实证 | 翻案因 |
|---|---|---|---|
| GOLD# 趋势 | 「成本毒杀 park」——多头 swap −7.1%/y 拖净 | **probe 首选** | 前席把 swap_long=−69.5 **惰性字段**当计费（SwapNone 型字段值不计）；SwapNone 实证=零仓储 → drag 消失，回测 +30%/y 复活；canon swap_bps=0.88 实收歧义留作 probe 终审步 |
| fx-meanrev | 首选 +4.2%/y（z2-fade 口径） | rank 2 弱正确认 | 同口径复算逐位复现（EURUSD −2.3% 一字不差）——降档因=小样本置信+本席补 RSI(2) 反证面 |
| carry | 边缘化（maxDD>总盈死穴） | 毙-残 | 本席补结构证据=计费变体 Disabled 物理不可交易——比「边缘」更硬 |
| xvenue | 毙 | 毙+副产 | 一致；本席补 EXR 空侧零成本对冲腿资产 |
| macro | 未验证低置信 | 毙-缺件 | 一致方向，补 JGB/gold-spot 缺项明细 |

**方法论留档**：venue swap 字段须先核 `swap_type`（SwapNone/InPoints/PercCurPrice
三型混存——字段值≠计费值），前席毒杀判即倒在此坑；T-0143 换算式须在
type=InPoints 域内使用。

## 8. 落地物（执行另立项，本票只交付结论）

1. **GOLD# 趋势 paper 探针票**：前提=bridge.xmglobal.symbols 馈送键（dirmom/
   eval 宇宙可见）+一夜真仓 swap_type 终审（免/费定性）；参数=Donchian 60/20、
   0.01 手、出场结构守。
2. **EXR 零成本空头对冲腿**登记：venue_candidate/execfam 面备注 BTCUSDm·
   XAUUSDm·EURUSDm·USDJPYm 正侧零 swap——对冲册选型原料。
3. **FRED 补 JGB10Y/GOLD 序列**（可选）：族⑤复活前提。
4. 网格面：AUDUSD# paper 观察位（#54596 结论=条件可行非立项）。

## 附录 A：数据锚（实拉时间戳与文件）

- params_xmglobal.json：2026-12-02 01:34–01:41 UTC · 12 符（swap/digits/points/
  spread/bid/ask/ct 全字段）；params_exness.json：01:38–01:42 UTC · 8 符
- hist_*_D1.csv：D1 n=647–913 [2024-06-03..2026-12-02] · XM 12+EXR 8 符
- hist_*_H1.csv：H1 n=3483–3652 [2026-05-04..2026-12-02] · XM 7 符
- 生产互证：md_signal mt5_swap 2026-12-01 23:00Z 批 XM 全谱（USDJPY +47.8898
  bps 与本探针直拉换算逐位一致）
- fin_symbol_dialect 确认行：xmglobal EURUSD#/GOLD#/BTCUSD#/SILVER#/GAUUSD#/
  ETHUSD#/GBPUSD#；exness BTCUSDm/ETHUSDm/EURUSDm/GBPUSDm/XAUUSDm/XAGUSDm
