# 新闻驱动慢错价获利面量化 digest（O-62622）

> 求知调研交付件——薄市场（代币化股票周末定价/新品上市初/低流动
> 山寨）新闻-价差传导**时滞与幅度**实证。**明确排除速度 alpha 面
> （HFT 主场不进入）**。交付=题域事实+来源+对 O 可动作点+
> 收益公式+成本公式+失败方式三件套；证伪是合法答案。
> 调研日 2026-12-07；零交易零下单；全部外部事实逐条带出处链接，
> O 侧实证=md_klines 库内复算（查询见 §7）。

---

## 0. 判决（先给结论）

**现象为真且量级已实证，但可收割形态是「分钟-小时-日」级慢错价，
不是 tick 级。** 四个题域面全部有独立实证互证「薄市场传导滞后
真实存在且幅度可观」；对 O 最可动作的落点不是新 venue，而是
**已在册面上的结构性窗口**：

1. **OKX stock_token 永续周末窗（首选候选面）**——247 只股票
   代币永续宣称 24/7 交易，而标的股票周五 20:00 ET→周日 20:00 ET
   休市、预言机冻结周五收盘。库内实证（本仓复算+姊妹票 #62222
   互证）：AAPL/NVDA/TSLA/COIN perp 周末漂移（Fri16:00UTC 收→
   Sun16:00UTC 收）**-4.3%~+29.6%**、日界跳空≈0（-0.04~+0.02%
   =连续重定价非陈旧打印伪影）、周末成交量为工作日 19-66%。
   这是「新闻/宏观在休市窗内只作用于衍生品价、现货锚冻结」
   的教科书级慢错价结构，数据已在库——**量化底账 #62222 已交付
   （16-32 周末×10 SWAP：漂移 1.17-8.26% 中位≈4%），本件增量
   =时滞文献+成本/失败框架+证伪判据，面 1 落地应与 #62222
   聚合消化不重复立案**。
2. **山寨滞后面（次选）**——BTC/ETH 大波动后低流动性山寨呈
   单向滞后漂移，学界高频实证策略在 1-min 粒度已证盈利；
   O 尺度版本=小时级，edge 更小但无需 HFT。
3. **listing 初窗（风险覆盖非独立 edge）**——公告后 5min-1h
   冲高真实（Binance +6~9%、Upbit +23%），但 24h 中位 -4.8%
   ~-24%、周中位 -8.9%——更适合作为「追高即死」的风控注记。
4. **Polymarket 量级参照（不可动作）**——预测市场头条→峰值
   中位 **80.1 分钟**（n=90,633），是「慢」的基准刻度；
   venue 准入对 O 未证实（美区 geo 限制在案），仅作量级锚。

**证伪判据已写明（§6）**——若周末窗 dislocation 不超周Spread
2× 或周一开盘恒向 perp 侧收敛（perp 才是对的），面即死。

---

## 1. 题域事实 A：传导时滞（lag）实证

| 面 | 实证 | 量级 | 出处 |
|---|---|---|---|
| 预测市场 | 头条→价格峰值中位 **80.1min**；90,633 个 ≥2¢ 反应样本，无一类目 <75min；「市场是碾过去不是跳过去」 | 慢=分钟级下限 | Vera Research Note 08 (2026-07) `vera.cryptobriefing.com/research/minutes-myth.pdf` |
| 预测市场 | 决定性新闻后 15min 内赔率不动占 **4/5**；24h 后 45% 顺向/33% 反向；定时经济数据例外=瞬时定价 | 15min 内基本零反应 | Kronical 415 案 `kronical.ai/blog/how-fast-do-prediction-markets-react-to-news/` |
| 预测市场·学术 | 基准概率 1min 变化→市价仅 **0.64-for-one** 同步吸收；缺口预测随后数分钟漂移；**流动性越低 underreaction 越大** | 低流动=更慢 | arXiv:2606.07811 `arxiv.org/html/2606.07811v1` |
| 加密新闻 | 事件 CAR 在 (-3,6)/(0,6) 窗口持续分歧，**信息流可迟至事件后 6 天**；负面事件反应强于正面 | 日级尾巴 | Applied Economics 2020 `doi.org/10.1080/00036846.2020.1745747` |
| BTC→山寨 | BTC 对山寨**单向 Granger 因果**；小市值币对 BTC 波动呈显著延迟响应；低流动→响应更慢；滞后交易策略跨 regime 跑赢 B&H | 分钟级（1-min 数据） | Springer Asia-Pac Fin Markets 2026 `link.springer.com/article/10.1007/s10690-026-09589-z` |
| 价格延迟×流动性 | 75 币横截面：价格延迟与流动性**高度相关**，近三年均值显著下降 | 横截面定律 | Köchling/Müller/Posch, Economics Letters 2019 `doi.org/10.1016/j.econlet.2018.10.025` |
| 价格延迟×流动性·疫情 | 非流动+高波动五分位组价格延迟比流动组高 **0.17~0.26**（疫情期更大） | 五分位差 | JRFM 2024 `mdpi.com/1911-8074/17/5/193` |
| tick 级界桩 | BTC→ADA lead 16-118s 均值 ~57s（2019-2021 逐月测）——速度面下限参照，**本票明确排除** | 秒级（排除面） | IMFI 2023 `doi.org/10.21511/imfi.20(1).2023.15` |
| 新闻-币对反应 | NewsVsPrice 方法论：剥 BTC beta 后看 15min/1h/4h/24h 自身动量——慢窗=分钟到小时 | 方法论锚 | `newsvsprice.com/methodology/` |

**时滞判读**：学术+市场双面一致——传导延迟是**流动性的减函数**，
且存在「分钟级下限~日级尾巴」的宽谱。排除速度面后，O 可够到的
是 **≥15min 级**的窗（Polymarket 80min 中位数证明该窗真实且
可观测），小时级更稳。

## 2. 题域事实 B：幅度（magnitude）实证

| 面 | 实证 | 量级 | 出处 |
|---|---|---|---|
| kimchi 溢价 | 韩元交易所比全球均价高 **+2.27%**（2016-2020 均值），2018-01 峰值 **+54.48%**；资本管制+微观结构摩擦使价差持续存在 | 常态 2%+/极端 50%+ | SSRN 3189051 `papers.ssrn.com/sol3/papers.cfm?abstract_id=3189051` |
| 套利衰减 | 跨所价差套利幅度 2018-04 后**大幅下降**，此后几乎无利可图——价差被 informed trading 压缩 | 效率化趋势 | J. Financial Markets 2023 `doi.org/10.1016/j.finmar.2023.100817` |
| listing 初窗 | ListedOn 7,177 上市：首日高点中位 **+9.3%**（对首小时收盘）、首日低点 **-11.7%**、首日末 **-2.5%**、周末中位 **-8.9%**；54%/60%/66% 在 1h/1d/1w 后低于首小时 | 首日离散极大 | `listedon.org/en/research/price-after-listing` |
| listing 公告 | getcoinsight 536 事件：公告后 5min 计 Binance 中位 **+6.1%**/1h **+9.2%**→24h **-24.0%**；Upbit 韩元盘 +23.3%@5min/+27.4%@1h | 公告即拉盘后回吐 | `getcoinsight.com/en/research/new-listing-pump-by-exchange` |
| listing 普查 | HKIFOA 34 币×7 所：首 24h 普涨次日回吐；**晚挂牌的所表现更差** | 时序结构 | `hkifoa.com/.../crypto-currency-exchanges-simplicity.pdf` |
| 周末流动性成本 | BTC 周末交易成本 **+11%**、$100k 有效深度 **-9%**、挂单深度 **-5%**；BTC-USDT 买卖价差周末 **0.012%→0.028%（×2.3）**；周末成交量占比 25%→16-17% | 薄窗成本量化 | BridgePort/Kaiko via Bloomberg `archive.ph/vp1Q4`；TheBlock 2024-02 `theblock.co/news/markets/2024-02-27-...`；DailyCoin 2026-04 `dailycoin.com/bitcoins-weekend-gap-etfs-shift-liquidity-to-u-s-hours/` |
| 时段成本 | $100k 市价单成本 21:00 UTC 最高（+72%）、11:00 UTC 最低（-22%）——流动性日节律 | 时段择时 | `costdepth.io/research/best-time-of-day-to-trade-crypto` |

**幅度判读**：错价幅度分两层——**常态薄窗错价 2-10%**（kimchi
常态、周末价差×2.3、listing 首日离散 ±10%）与**事件窗错价
20-50%**（kimchi 峰值、NVDA perp 周末 +29.55% 实证）。事件窗
幅度大但触发依赖新闻/催化，属「新闻驱动」本题核心。

## 3. 题域事实 C：代币化股票周末窗（O 直取面实证）

**结构**：标的股票仅工作日 ~6.5h 交易（盘前/常规/盘后合计约
16h，周五 20:00 ET→周日 20:00 ET 全市场休市）；代币化股票
衍生品（OKX stock_token SWAP 等）24/7 连续交易。

- **预言机冻结**：Chainlink 24/5 股票 feed 周五 20:00→周日
  20:00 ET 停更，借贷市场按周五价给休市窗内代币估值——
  ChainReport 实测 **25 个公开 feed 中 16 个偏离链上市场
  >1%**（`chainreport.co/weekend-gap/`）。
- **发行方定价**：Ondo 周末/假日 Off-Hours 用自有定价机制
  （非市场价），价差与常规时段不同（`docs.ondo.finance/
  ondo-stocks/off-hours-trading`）；Chainlink 24/7 盘后价=多
  perp 场聚合报价+陈旧输入过滤（`chain.link/blog/
  introducing-chainlink-24-7`）。
- **休市窗价=「有人定的价」**：cryptomarkets.tools 指南明载
  周末代币化股票价由报价 venue 按自身规则设定，预言机
  `marketStatus=closed` 时持有陈旧值（`cryptomarkets.tools/
  guides/what-a-tokenized-stock-is`）。

**O 侧库内实证（§7 复算，与 #62222 互证）**：OKX
`instCategory=3` stock_token SWAP **247 只 live**；`md_klines`
1D bar（ts=16:00 UTC 日界）**周六/周日全有**且成交量真实
（NVDA 周日 777 万张 > 工作日均值——非 mark 价幻影）；
本仓 7 周末×4 代表股复算：周末漂移 **-4.34%~+29.55%**
（NVDA 11-22 周末 +29.55% 事件窗极值）、Mon-bar 开盘 vs
Sun-bar 收盘跳空 **-0.04%~+0.02%≈0**（连续价，#62222 的
0.01-0.42% 同结论互证）、Mon bar 全程（含周一美股时段）
**-9.61%~+6.95% 双向**——漂移延续与否须按事件分，不是机械回补。

## 4. 对 O 的可动作点（按 证据强度×可达性 排序）

| 序 | 面 | 证据 | 可达性 | 建议形态 |
|---|---|---|---|---|
| 1 | **stock_token perp 周末窗** | §3 全部+库内实证+#62222 底账 | **数据已在库**（md_klines 247 只 24/7 bar）；交易=OKX 在册 | **与 #62222 聚合**：其已交付漂移分布底账+证伪锚，下一步=「周末漂移→周一/正股开盘走势」回归 backtest（数据全在库零外部依赖）；本件补=新闻 overlay 分层（漂移是否新闻驱动）+成本/失败框架 |
| 2 | **山寨滞后面（小时级）** | §1 Springer/Köchling/MDPI | md_klines 535 SWAP+md_ticks 在采 | 事件研究：BTC/ETH ±2% 日→低流动性组次日 4h 漂移 vs 流动性 rank；单调梯度=活，平=死 |
| 3 | **listing 初窗** | §2 ListedOn/getcoinsight | 新上市检测=venue 普查面已在（venue_inst_new） | 作风控注记非独立 edge：公告后追高=统计负期望；可作「上市初禁开新仓」规则料 |
| 4 | Polymarket 类预测市场 | §1 80min 中位=量级锚 | **准入未证实**（美区 geo 限制） | 仅参照——若未来 venue 普查命中同类可交易预测市场面再启 |

**排除确认**：tick 级 BTC→山寨 lead（秒级）与 HFT 做市=票面
明禁的速度 alpha 面，不进入任何建议。

## 5. 收益公式（机算式）

对「滞后重定价」类交易（面 1/2 同构）：

```
edge_bps(t)   = |P_fair(t) − P_mkt_laggard(t)| / P_mkt × 10⁴   （信号时点）
EV_trade($)   = N × [ p_hit × edge_bps − p_miss × giveback_bps ] × 1e-4
              − costs_bps × N × 1e-4
costs_bps     = taker_fee + 半价差(薄窗×2.3) + 冲击滑点(∝√(Q/V)×参与率)
              + funding_8h × hold_h/8 + adverse_selection_markout
年化         = EV_trade × trades_yr × (capital / notional_per_trade)
```

面 1 实例化（stock perp 周末窗，与 #62222 聚合）：
- 信号：`|perp 周末漂移| > θ`，θ 初值=**2×漂移中位绝对值**
  （#62222 实测中位≈4% → θ≈8% 下限；事件窗实测达 29.55%）。
- 方向两径对立待裁：a) 逆向 fade 极端漂移；b) 顺向动量。
  库内事实：日界跳空≈0=漂移是连续重定价非伪影；Mon bar 全程
  双向（-9.6%~+7.0%）=延续/回吐按事件分。**须先验区分
  「新闻驱动重定价 vs 薄簿噪声漂移」**（§6 失败方式 1）——
  #62222 已立「漂移→周一走势」回归 backtest 为下一步，本件
  增量=给该回测加新闻 overlay 分层。
- **诚实缺口**：P_fair 周末无权益锚——周五收盘后无现货价，
  公允价代理=周一美股时段内的 perp/正股印价；15m/1h bar
  采集覆盖待核（现仅见 1D 在用）。

面 2 实例化（山寨滞后）：
- 信号：BTC 1h |ret| > τ（如 2%）→ 按流动性 rank 取滞后组；
- edge_bps = 滞后币种后 4h 漂移幅度（对 BTC beta 剥离后）；
- 成本同上但价差无周末乘子；容量=该币种 1% 深度以内。

## 6. 成本公式与失败方式（三件套之二/三）

**成本公式**（薄窗放大系数实测锚）：

```
costs_bps(薄窗) = base_cost_bps × 周末乘子(≈2.3 spread / +11% 成本 / depth -9%)
                + 厚度冲击：cost ≈ σ_d × √(Q / ADV_薄窗)   （Q=单量,ADV=薄窗日均）
                + 逆向选择：toxic_flow_frac × E[markout|toxic]
```

kimchi 溢价 2.27% 常态存续的直接原因=**套利成本>错价幅度对
多数参与者成立**——成本公式不是细节是 edge 的存在性条件。

**失败方式（六条，按杀伤力排序）**：

1. **伪错价=知情流定价**：休市窗内 perp 价格可能就是对的——
   周末 perp 流本身即是价格发现（标的无处可去），你 fade 的是
   知情方向。判别需新闻 overlay：无新闻支撑的 dislocation
   才可疑。
2. **毒性逆选择**：跨宽价差成交=对手方知你在收错价，markout
   为负（kimchi/周末价差×2.3 的微观结构根源）。对策=只在
   maker/限价侧收或接受更高 θ。
3. **容量死**：edge 只在最小手数以下或簿深不足时存在——
   listedon 66% listing 周内为负证明「看着有肉」多为陷阱。
   判据：edge_bps > costs_bps × 3 才入候选。
4. **均值回归抢跑**：Polymarket 中位 80min 才到峰值——慢入场
   买在碾压段顶部；入场时点窗内位置比方向更关键。
5. **结构性不可达**：geo 限制（Polymarket 美区）、资本管制
   （kimchi 韩元出入）、发行方方法论钉死（代币化股票周末
   「市场估算」价可被 issuer 调整）。
6. **回测前视偏差**：新闻时间戳 vs 市场信息集错位；listing
   样本 survivorship；perp mark price 口径≠可成交退出价
   （OKX mark 或用自有指数——dislocation vs mark 不等于
   dislocation vs 可平仓价）。

## 7. 证伪判据与复算证据

**证伪路径（合法答案）**：

- **面 1 证伪**：在 #62222 已立的「周末漂移→周一走势」回归
  backtest 上加新闻 overlay 分层：若漂移方向与周一正股开盘
  变动相关性≈0 且幅度无回归（#62222 原证伪锚），或新闻驱动
  子样本内漂移不超成本线→面死，留证伪判词。
- **面 2 证伪**：md_klines 事件研究（BTC ±2% 日→滞后组次日
  4h 漂移 vs 流动性 rank）：无单调梯度→死。
- **数据缺口先补**：stock perp 15m/1h bar 采集覆盖核查
  （md_klines 现仅见 1D 在用——周级粒度不足以分辨窗内路径）；
  周五收盘权益锚源（frankfurter 系无股票——需 Stooq/Yahoo
  EOD 或 ctx 源评估）。

**O 侧复算（本 digest 实证，查询可重放）**：

```sql
-- ① stock_token SWAP 普查（OKX 公共 API instruments?instType=SWAP
--    instCategory=3 → 247 只 live；AAPL-USDT-SWAP instIdCode=251760）
-- ② 周末 bar 存在性：md_klines bar='1D' inst_id='AAPL-USDT-SWAP'
SELECT to_char(ts,'Dy') dow, count(*) FROM md_klines
 WHERE inst_id='AAPL-USDT-SWAP' AND bar='1D'
 GROUP BY 1 ORDER BY 1;
-- 结果：Fri17/Mon16/Sat16/Sun16/Thu17/Tue17/Wed17 —— 周末全有
-- ③ 周末漂移+日界连续性复算（7 周末×4 股；bar ts=16:00UTC 日界，
--    dow 标签=bar 起始日；fri=前一交易日 16:00UTC 收，sun=周日 16:00UTC 收，
--    mon_o/c=次日周一 bar 开/收）：
--    周末漂移 Fri收→Sun收：AAPL -4.34~+2.49%、NVDA -4.34~+29.55%、
--      TSLA -1.25~+10.26%、COIN -3.82~+7.10%（NVDA 11-22 周 +29.55% 极值）
--    Mon开−Sun收 跳空：全样本 -0.04%~+0.02% ≈0（连续重定价，非伪影）
--    Mon收−Sun收 全程：-9.61%~+6.95% 双向（NVDA 11-22 周 -9.61% 部分回吐、
--      COIN 11-01 周 +6.95% 延续）
--    ⚠ 口径教训：date_trunc('week') 分组会把 Sun bar 错配进前一块——
--      跨日界配对必须按 dow 名+日期邻接显式 JOIN（本件首版曾错配成
--      「周一跳空回补」伪影，已修正——教训本身值得留档）
-- ④ SWAP 全谱：md_klines inst_id ~ '^[A-Z]+-USDT-SWAP$' count=535
```

## 8. 来源清单（逐条）

1. Vera Research Note 08 "The Minutes Myth" (2026-07)：
   `https://vera.cryptobriefing.com/research/minutes-myth.pdf`
2. arXiv 2606.07811 "When Do Markets Fully Process Public
   Information?"：`https://arxiv.org/html/2606.07811v1`
3. Kronical "How fast do Polymarket odds react to news?"：
   `https://kronical.ai/blog/how-fast-do-prediction-markets-react-to-news/`
4. Applied Economics 2020 announcement effects：
   `https://doi.org/10.1080/00036846.2020.1745747`
5. Springer 2026 BTC→ALT 高时滞传导：
   `https://link.springer.com/article/10.1007/s10690-026-09589-z`
6. Köchling/Müller/Posch 2019 price delay：
   `https://doi.org/10.1016/j.econlet.2018.10.025`
   （IDEAS 页 `ideas.repec.org/a/eee/ecolet/v174y2019icp39-41.html`）
7. JRFM 2024 price delay×liquidity×COVID：
   `https://www.mdpi.com/1911-8074/17/5/193`
8. IMFI 2023 BTC-ADA tick lead-lag（界桩）：
   `https://doi.org/10.21511/imfi.20(1).2023.15`
9. NewsVsPrice 方法论：`https://newsvsprice.com/methodology/`
10. SSRN kimchi premium 3189051：
    `https://papers.ssrn.com/sol3/papers.cfm?abstract_id=3189051`
11. J. Financial Markets 2023 跨所套利衰减：
    `https://doi.org/10.1016/j.finmar.2023.100817`
12. ListedOn listing 后表现 7,177 样本：
    `https://listedon.org/en/research/price-after-listing`
13. getcoinsight listing pump 536 事件：
    `https://getcoinsight.com/en/research/new-listing-pump-by-exchange`
    及 `https://getcoinsight.com/en/research/exchange-announcement-study`
14. HKIFOA 34 币×7 所 listing 研究：
    `https://hkifoa.com/wp-content/uploads/2024/11/crypto-currency-exchanges-simplicity.pdf`
15. Bloomberg/BridgePort 周末流动性 2026-02：
    `https://archive.ph/vp1Q4`
16. TheBlock Kaiko 周末量占比 2024-02：
    `https://www.theblock.co/news/markets/2024-02-27-bitcoin-weekend-trading-279353`
17. DailyCoin 周末价差×2.3/深度-9% 2026-04：
    `https://dailycoin.com/bitcoins-weekend-gap-etfs-shift-liquidity-to-u-s-hours/`
18. CostDepth 时段成本：
    `https://www.costdepth.io/research/best-time-of-day-to-trade-crypto`
19. Ondo Off-Hours 定价：
    `https://docs.ondo.finance/ondo-stocks/off-hours-trading`
20. Chainlink 24/7 盘后定价：
    `https://chain.link/blog/introducing-chainlink-24-7`
21. 代币化股票周末价溯源指南：
    `https://cryptomarkets.tools/guides/what-a-tokenized-stock-is`
22. ChainReport 周末缺口实时追踪：
    `https://chainreport.co/weekend-gap/`
23. OKX instruments API（stock_token SWAP 实测，§7①）：
    `https://www.okx.com/api/v5/public/instruments?instType=SWAP`

## 9. 交付边界声明

- 本件=调研 digest，**非策略提案非下单依据**；面 1/2 若继续，
  下一步=数据缺口补齐（15m/1h bar+周五收盘锚）+普查统计，
  达标后走 `fin_opp_hypothesis` 窄门立卡（研究员席径）。
- 全部外部事实为公开资料转述，出处逐条在 §8；O 侧实证=
  库内 md_klines 复算（§7 查询可重放），未触任何 mutating 面。
- 与姊妹票 #62222（代币化股票跨 venue 错价+周末漂移底账）
  **高度重叠已聚合**：彼票已交付面 1 的量化底账（10 SWAP
  ×16-32 周末：漂移中位≈4%、Mon 跳空≈0.2% 无回补、周末量
  19-66%）与证伪锚+下一步 backtest 建议。本件增量=①新闻
  传导时滞文献谱（80min 中位/underreaction∝低流动）②成本/
  失败方式三件套③listing 初窗与山寨滞后两副面④本仓 7
  周末×4 股独立复算互证。面 1 落地一律走 #62222 聚合径，
  不重复立案。
