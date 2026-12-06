# 代币化股票跨 venue 错价调研 digest（工单 O-62222）

> 取证日 2026-12-07。数据源=本仓 prod PG（md_klines/md_funding 实测）+
> 公开研究（Talos/Coin Metrics、Bitquery、CoinPaprika、stockcex、
> ArbiLayer、CoinGlass、OKX 官方文档）。约束=加密侧内循环
> （判词#73676：不越过 binance execute/IBKR 物理条件）。

## 0. 一句话结论

**跨所搬砖面≈无肉**（毛差 0.1–0.6%、费后净差≈0 或负）；**真机会面在
OKX 内部的「周末薄定价」与「新品上市初窗口」**——stock_token
SWAP 24/7 交易而正股周末休市，周末漂移实测日均 1.2–8.3%、量能为
工作日 19–66%，错价真实存在但方向预测力弱（外部研究命中率 56%）；
新品上市前 5 日振幅 8–11%、量比 1.3–3.3×。**当前可执行面=OKX
单所**（X-prefix 现货孪生+stock_token SWAP 同户），跨所面须业主
供新 venue 凭据才解锁。

## 1. 工具面盘点（venue 实况）

| 面 | 实况 | 出处 |
|---|---|---|
| OKX stock_token SWAP | ≥10 件 live：V/VICR/VRT/USAR/UVXY/UNH/UNITREE/TWST/TXN/UMC-USDT-SWAP（USDT 结算、线性、lever≤20、minSz 0.01–0.1、24/7 含周末——md_klines dow6/7 实证） | 本仓普查升件#69147-69156 批 |
| OKX Unified Tokenized Stocks 现货 | X-prefix 命名（XV/XVICR/XVRT/XUSAR/XUVXY/XUNH/XTWST/XTXN-USDT，cat=3 live）——OKX「统一订单簿」：多发行人并入同一盘口，xStocks 首发 | OKX 帮助中心+本仓普查 |
| xStocks 框架 | 231 只美股代币、OKX/Bybit/Kraken/MEXC/Gate 五所现货、24h 合计≈$66M——**极薄** | stockcex 2026-10 |
| 发行人结构 | xStocks=1:1 实股托管+分红再投资倍数（NFLXx 拆股后=10）；Ondo=全收益追踪型（结构不同不可直接比价）；赎回仅白名单 minter——散户二级市场折溢价风险自担 | Talos/stockcex/OKX 条款 |

## 2. 周末定价面（本仓实测量化）

md_klines 1D（bar=1D、confirm=1），10 只 SWAP 周末样本
（2026-08~12，16–32 个周末/只）：

| 指标 | 实测区间 | 中位量级 |
|---|---|---|
| 周末漂移 \|Sun收−前Fri收\|/Fri收 | 1.17%（UNH）–8.26%（UMC） | ≈4% |
| 周一开盘跳空 \|Mon开−Sun收\| | 0.01%–0.42% | ≈0.2%——**无回补跳空**，周末价直接延续 |
| 周一全日波动 \|Mon收−Sun收\| | 0.84%–6.36% | ≈3.5% |
| 周末量/工作日量 | 19.3%（TWST）–66%（VICR）；离群 UNITREE 91%/UMC 162%（新闻周末） | ≈40% |
| 日内振幅 (h−l)/o | 1.97%–12.36% | ≈7% |

**判读**：周末漂移真实且幅度可观（薄量下 1–8%/周末），但
Mon 开≈Sun 收说明该漂移**不被市场判为错误定价而是连续价**
——错价在「相对正股公允价」而非「相对自身历史」。正股周一
开盘价才是锚；代币周末价=无锚自由定价。

**外部研究互证**：
- Bitquery 13 周末研究：代币周日 18:00 ET（CME 期货重开）仅
  反映周一正股变动的 ~10%，周一 9:30 前升至 ~85%；**周日方向
  命中率 56%**——周末段本身预测力≈噪声，真实价格发现集中在
  「周日 18:00 ET→周一开盘」隔夜窗（期货先行）。
- CoinPaprika 周末案：NVDAx 周末 +1.11%/TSLAx −1.69% 漂移实证；
  收盘后缺口常态 0.04–0.32%（SPYon 最宽 0.99%）。
- Talos 溢价监测：NVDAx 平均溢价 3.1bp（58.6% 开市时长）、
  NVDAon 14.1bp（88.9%）——开市时段溢价温和。

## 3. 跨 venue 价差面（外部实测）

- **AAPLX 五所实时**（ArbiLayer）：价格区间 0.38%，最优净差
  +0.14%（Gate→Bybit 现货）——费后≈零和；多数方向净差为负。
- **HOODX**（CoinGlass）：Gate +0.48% vs Bybit −0.13% vs 全局
  ——0.61pp 为观测最宽，仍属薄尾。
- **单位幻觉警示**（stockcex 三层拆解）：按代币 vs 按每股报价、
  分红倍数（NFLXx=10 放大 10×）、USDT/USD≈0.1%——表观价差大半
  是口径伪影，真实跨所差≈0.1% 量级。
- **Talos/Coin Metrics 定论**："cross-exchange spreads, net of
  all fees, yield no profit"；盘后链上买入量 −30%。

**判读**：同一 xStock 跨所搬砖在费后无肉——价差被做市/套利者
压至费线内。除非出现结构性错位（新所上线初期、赎回通道中断、
单边巨量），常规跨所面不成立。**且 O 现仅 OKX 凭据——跨所腿
物理不可达**（新平台=业主红线供物件）。

## 4. 新品上市初错价面（本仓+外部）

**本仓实测（首 5 交易日 vs 其后）**：

| inst | 上市日 | 首5日振幅% | 后段振幅% | 首5日量/后段量 |
|---|---|---|---|---|
| VICR | 10-13 | 10.82 | 10.49 | 1.60× |
| UMC | 11-01 | 10.73 | 7.57 | 2.99× |
| UNITREE | 08-18 | 9.81 | 5.62 | 0.38×（老样本偏） |
| TWST | 10-19 | 8.44 | 9.02 | 3.26× |
| V | 10-15 | 1.80 | 1.99 | 2.22× |

新上市前 5 日振幅显著高于存量（UMC/TWST/VICR/UNITREE 首周
8–11% 日振幅），量能放大 1.3–3.3×——**上市初=高波动+相对
厚量**的可交易窗。

**外部锚**：Anthropic $ANT 代币化股（2026-11-19）——IPO $83
→首日开 $111.50（+34%）→收 $97.17；代币上市滞后纳斯达克仅
9 分钟，首小时 $22.6M、24h $100M+；同日 Binance ANTB+Gate
ANTON 双所同步开盘。Binance bStocks 新上市三件（腾讯/Minimax/
Z.AI，12-01）首小时成交 $568K/$116K/$50K——**新上市流动性
分层极陡**。

## 5. 可动作点（对 O 的映射，按可达性排序）

1. **【可达·本仓数据可回测】周末薄定价面**：10 只 SWAP×~16
   周末的 1D 序列已在库。候选策略形：
   a) 周日尾盘/周一开盘的**极端周末漂移反转**（|漂移|>2×中位
      则反向）——前提=漂移多为噪声（Bitquery 56% 命中佐证
      方向不可依赖，但幅度回归待验）；
   b) **隔夜窗**（周日 18:00 ET 后）动量——期货重开后代币
      向正股收敛的 75% 段（10%→85%）是真价格发现，方向性
      比周末段强；
   c) **OKX 内部基差**：SWAP vs X-prefix 现货孪生——现货侧
      md_klines 缺口（普查已注），须先补 tick/1m 采集再评
      基差面；
   成本项：taker 双边≈0.10%（OKX 现货/合约档）+周末薄量滑点
   （量能仅 40%→盘口深度折半估）；失败方式=新闻驱动漂移
   （财报/宏观）反向单被趋势碾压、周一正股跳空>代币漂移。
2. **【可达·需新族提案】新品上市初窗**：stock_token 新上市
   instCategory=3 批量上线（普查在喂），首 5 日振幅 8–11%
   +量比 1.3–3.3×——可挂「上市初高波动捕捉」族假想卡（须给
   收益公式+证伪锚，窄门 tools/hypo card）。
3. **【不可达·业主供物前置】跨所搬砖**：毛差 0.1–0.6% 费后
   ≈0，无论如何不建议现阶段投入；若未来 Bybit/Kraken 凭据到位
   重估（xStocks 同一代币跨所=无发行风险纯价差）。
4. **【风控注记】** stock_token=USDT 结算永续——周一正股开盘
   可能跳空>代币周末价（隔夜新闻），持仓过周末=裸跳空风险；
   funding 在薄周末可能异常（md_funding 93 行/合约在库可查
   但本 digest 未逐合约核——动手前必查）。

## 6. 证伪锚与下一步

- **证伪**：若回测显示周末漂移方向与周一正股开盘变动相关性
  ≈0 且幅度回归不存在（|Mon开−Sun收|≈|Sun收−Fri收|），则
  周末面无可收割错价→销案；
- **下一步（建议工单）**：①以本仓 md_klines 跑 10 SWAP×16
   周末的「周末漂移→周一走势」回归（数据全在库，零外部依赖）；
   ②X-prefix 现货 tick 采集立项（基差面前置）；③若①出正期望
   →立 family 假想卡走窄门。

## 来源

- 本仓 prod PG：md_klines（10 SWAP 1D 全史）、md_funding（在库）、
  ops_event 普查升件#69147-69156（instCategory=3 实读）
- Talos/State of the Network「Stock Market that Never Sleeps」
  （NVDAx/NVDAon 溢价+lead-lag 210 交易日）
- Bitquery「Tokenized Stocks Trade All Weekend but Price In
  Monday Late」（13 周末、519 stock-weekends）
- CoinPaprika「Do Tokenized Stocks Track the Real Share Price?」
  （NVDAx/TSLAx/GOOGLx/SPYx/SPYon 周末漂移实测）
- stockcex「同一只股票代币七种价格」+ xStocks 发行人页
  （单位/倍数/汇率三层拆解、231 只五所 $66M/日）
- ArbiLayer AAPLX 实时价差页、CoinGlass HOODX 跨所溢价页
- OKX 帮助中心「Unified Tokenized Stocks」+上市公告
  （统一订单簿/24-7/盘后定价=last close+market estimate）
- OurCryptoTalk/PANews：Anthropic $ANT 代币化上市全记录
  （+34% 首日、Solana 9min 滞后、$100M/24h）
