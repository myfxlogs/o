# 双币 vol 收割族研究（O-60900）——考古 / 量化 / 纪律预研

> 研究件，**零交易零下单**。工单：`/opt/o-research/prompts/O-60900-vol-harvest-research.md`
> 数据窗：`ops_event` 2026-10-29→12-04 08:45；`md_dcd_product` 2026-10-28→12-04 08:56；
> OKX BTC/ETH 1D 2021-12-31→2026-12-03（1,799 根）。
> 证据：本目录 `data/`（清单见 §6）。复现脚本：`data/scripts/`。

---

## 0. 判决（先给结论）

**旧族判负，不入 live 谱。** 以 2026-10/11 的实际报价与配置（浅虚值 10–11% OTM、
无 regime 闸、APR 7–28%），该族的期望值为负，且唯一一笔真实 put 结算亏 **-22.31%**。
按工单「证伪合法」条款，**不为旧配置复役**。

但研究同时发现一个更精确的结构：**同一族在 2026-11-23 之后的崩盘高 IV 报价下，
期望值转为正（15/15 格），可这个正 EV 窗口恰好全部落在「regime 禁售」区间内。**
这构成一个「波动率收割悖论」：

| 状态 | 报价 APR | 历史 breakeven | EV | 纪律 |
|---|---|---|---|---|
| 平静/上行（可交易） | 7–28% | 2.5–45% | **12/13 格负** | 允许，但没肉 |
| 崩盘/下行（禁售） | 27–100% | 1.1–45% | **15/15 格正** | 禁止，但有肉 |

因此：

1. **旧族（浅虚值、无闸、按平静期报价）判负**——真实样本 -22.31%，2022 链在 20%
   cap 下 -6.4%（BTC）/ -12.5%（ETH），premium 覆盖率仅 0.13x/0.26x。
2. **新规格（深虚值 ≥15–25% OTM、期限 ≤30d、regime 闸、premium floor）仅获
   paper 候选资格**，不获 live 资格。它的正 EV 依赖「崩盘 IV 持续」这一不可靠前提；
   一旦 regime 复入平静，报价会回到 7–28%，正 EV 消失。
3. **可证伪的重研触发**：regime 闸复入后，若同档报价仍 ≥ 1.5× 历史 breakeven
   （而不是只在崩盘期高），再议 live。否则族维持 paper/退役。

一句话：**这不是「无风险息」，是卖尾部保险；平静期保费太薄，崩盘期保费够厚但不该卖。
旧族死于把薄保费当 carry，新族要活必须先证明「平静期也有厚保费」。**

---

## 1. 考古：2,190 行 dcd 事实账

### 1.1 族史五段

| 时间 | 事件 | 事实 |
|---|---|---|
| 2026-10-30 02:56 | MANAGE-151 全族退场 | 以「OKX venue 物理缺 DCD 产品类」为由，35 案同刻退场（`fin_econ_lesson#229-263`；ops_event #139/#141 部署收口） |
| 2026-10-31 | T-0276 枚举臂建制退役 | 三钉+双径部署；随后 DM 驳回：`enabled` 钉入 PG-md 副本被第九桥收割，SG 正本无行（#723/#756） |
| 2026-11-05 | T-0353/0355/0356 复役 | 根因=okx/dcd 目录面 `enabled=false` 连坐 `NeedFace` 不枚举；`fin_0114` 种 `enabled=false` + `fail_streak_n=3`；担保资产域隔离；T-0356 通过（#1975） |
| 2026-11-09 07:54 | 真单 66k put 开仓 | 50 USDT @ 66,000，spot ≈74.3k（11.2% OTM）；owner-executed（exec#1134 / 策略#287249） |
| 2026-11-17→12-04 | 残仓管理与结算 | 11-17 误判「幻影」并退役策略（#22845/#22846）；11-17 11:06 反证真仓（#22918）；11-19 结算消费件 #22919 落地；12-04 08:00 结算 |

**关键判断**：MANAGE-151 的「venue 物理缺」前提后来被证伪——11-22 数据裁
（O-33377）确认 `ordId 11401353` 真单结算、order-history 端点返真、O 自下单
exec#1134 实证；枚举臂 17 连败末因是基建失败（`context deadline exceeded`），
不是能力缺。**族不是被市场杀死的，是被「传感器坏了 + 人裁停臂」杀死的。**
但这不等于族能赚钱——见 §3。

### 1.2 为什么停：三层，不是一层

1. **前提层**：MANAGE-151 以 venue 物理缺退场（10-30）。后证伪。
2. **机械层**：11-10 12:56 枚举臂 17 连败自停（#9519）。根因=`review_rw` 缺
   `ops_headless` 权 → `touch_headless` 触发器 42501 → 整个事务丢；fin_0162
   13:10 部署授权（#9549）。臂停同时 `md_dcd_product` 断更。
3. **人裁层**：11-11 07:33 业主亲手驳回 gap#241/#242 复役；11-12 判词
   「零评估=业主钦停臂如实反映，非枚举环病灶」（#12199/#12299）。臂停到 11-23
   O-33377 数据裁才恢复采集。

**教训**：这不是「策略失败」，是「观测器官失败 → 人裁停臂 → 数据断更 → 无法复核」
的死锁。O-33377 的根因写得很准：模板 `enabled=f` 弄瞎了复核所需的传感器，
形成鸡生蛋死锁。**任何未来复役必须先修观测，再谈策略。**

### 1.3 真实盈亏：3 张 venue 真单 + 4 张 Binance 史单

`ops_event` 里 dcd 相关 2,190 行，但 **venue 真单只有 3 张**（`fin_strategy` 里
dcd_call×244/dcd_put×82 绝大多数是纸面/拟态件，零 venue order）。逐单：

| 单 | 产品 | 名义 | 开仓 | 结算 | 结果 | P&L |
|---|---|---|---|---|---|---|
| `11401353` | ETH-USDT-261021-2280-P | 10 USDT | 10-14 21:29 | 10-21 16:01 | 保 U 收息 | **+0.02603 USDT（+0.26%，≈14.1% APR）** |
| `11594773` | BTC-USDT-261204-66000-P | 50 USDT | 11-09 07:54 | 12-04 08:00 | 价内，按 66k 换 BTC | **-11.154 USDT（-22.31%）** |
| `11448262` | BTC-USDT-261225-95000-C | 0.0207 BTC | 10-21 | 12-25（待结） | 深虚 call，大概率回 BTC+息 | 待结；年化约 8.57% |

66k put 逐项（这是全案最重要的样本）：

- 本金：50 USDT / 66,000 = **0.00075758 BTC**
- 利息：**0.00000491 BTC**（0.648% of principal，24.8d ≈ **9.55% APR**）
- 结算：0.00076249 BTC × settlePx **50,946.8944** = **$38.846**
- P&L：**-$11.154（-22.31%）**
- 内在损失：$11.404（22.81% of principal）；利息 $0.250 → **覆盖率 2.19%**
- 若按 11-10 12:55 最近可观测报价 7.8% APR（0.509% premium）算，覆盖率 1.9%；
  按实结 9.55% 算 2.2%。**两种口径都不到内在损失的 3%。**

Binance 4 张 DCI 史单（`dcd_out` 358/542/358/541 = 1,799 USDT；`dcd_in`
+358/+542/+358/+541 全额退回）是入册前已结算的 pre-epoch 单，被补建基线后
结算腿永 fail-closed → 幽灵 **$1,799** 进入 `fin_position_view`，叠加 OKX 50
后总敞口 1,849 > `max_exposure 6000 × death_factor 0.1 = 600`，11-30 07:08 起
death-gradient 拒绝全部 open 意图（O-52774/O-52778，12-01 根修）。**这 4 张
不是策略单，是簿记毒面；但它们证明「结算腿缺失」能把整个开仓闸锁死。**

### 1.4 前人学费（写进纪律的三条）

1. **浅虚值不是「深虚」**：66k 在 spot 74.3k 时是 11.2% OTM；在 RV 36.9% 下
   只有 0.58σ，30d 历史行权概率 18.3%。「10% OTM」在加密波动率里只是近虚。
2. **premium 与行权损失数量级不对称**：0.5–0.65% 的票期收益 vs 22.8% 的内在
   损失，覆盖率 2%；一次行权吞掉 40+ 次利息。
3. **停臂必须留观测**：臂停 → 数据断 → 无法复核 → 人裁复役更保守。先修观测，
   再谈策略；否则每次停臂都在制造「无法证伪的空白」。

---

## 2. 行情采集：11-10 断更与现状

### 2.1 时间线

| 时间 | 状态 |
|---|---|
| 2026-10-28 10:26 | `md_dcd_product` 首行（本窗） |
| 2026-10-30 02:41 | C 侧采集停止；P 侧仅 BTC-USDT 单切片继续 |
| 2026-11-10 12:55 | 66k put 唯一一行报价（0.078 @ spot 74,298.5） |
| 2026-11-10 12:56 | 采集停止（与枚举臂自停同刻） |
| 2026-11-17 → 11-23 | 断更（12 天） |
| 2026-11-22 23:56 | O-33377 数据裁：`dcd_put#2/dcd_call#4 enabled=f→t`；surfaces() 摘 `t.enabled` |
| 2026-11-23 | 采集恢复，稀疏 |
| 2026-12-01 | 密集恢复；`dcd_quote_surface` 量表首行 12-01 04:51 |
| 2026-12-04 09:03 | 当日 12,852 行（C 7,089 / P 5,763）；BTC P 1,141 / ETH P 2,354；最新 09:03 |

**结论**：11-10 断更不是「产品没了」，是「枚举臂被模板禁用弄瞎」。O-33377
已修；当前采集健康（`md_dcd_product` 43,936 行，2026-10-28→12-04 08:56；
12-04 当日 12,852 行）。本票不重复 O-60910/O-33377 的鲜度普查根修，只记录
断更事实与当前覆盖，供量化使用。

### 2.2 `annualized_yield` 语义校准

`md_dcd_product.annualized_yield` 是**小数 APR**，不是百分比、不是票期收益：

```
premium_pct = annualized_yield × T_days / 365 × 100
```

66k 校准：报价 `0.078` × 23.8/365 = **0.509%**；实结利息 0.648% / 24.8d =
**9.55% APR**。同量级（报价行是 11-10 12:55 的快照，距下单 29h，实际成交
APR 略高）。**这条校准是全量化表的地基**；若把 0.078 读成 7.8% 票期收益，
会把 EV 高估 15 倍。

### 2.3 当前 quote surface

- 12-04 快照：`put_quotes.csv` 1,348 行（BTC/ETH 过滤后 871 行），
  `call_quotes.csv` 1,533 行（过滤后 1,079 行）。
- `dcd_quote_surface` 量表 142 行（12-01 04:51→12-04 08:32），每 30min 一拍，
  pass 1,078–1,160 行。
- 当前 IV ≈ 87–164%（按 BS 反解），RV30 = 58.3%（BTC）/57.7%（ETH），
  **IV/RV = 1.5–2.8x**。这是崩盘后的典型短 vol 溢价，不是常态。

---

## 3. 量化：权利金谱 × 历史行权概率

### 3.1 公式与口径

对 put 卖方（USDT 名义，现金结算/换币）：

```
premium_pct   = APR × T/365 × 100
exercise      = S_T < K = S_0 × (1-d)
loss_given    = 1 - S_T/K = 1 - R/(1-d)          # 相对名义
EV_term       = premium_pct - p_exercise × E[loss_given] × 100
EV_APR        = EV_term × 365/T
breakeven_APR = p_exercise × E[loss_given] × 365/T × 100
```

- 历史频率：OKX BTC/ETH 1D，2021-12-31→2026-12-03，1,799 根；窗口 h=7/30d，
  距离 d=5/10/15/20/25/30%；重叠窗口，n=1,769–1,792。
- 行权概率 `p` 是**无条件 5y 频率**；regime 条件频率（down/crash/below200）
  只用于压力测试，不用于放行（避免用「已经崩了」的条件给「正在崩」的报价背书）。
- `ES_ann` 是期望损失年化；`EV_term` 用实际期限 T 缩放 ES（`ES_h × T/h`）。
- 对照组：USDT Earn（OKX 3.5%，Binance 7.56%）、纯 BTC hold、纯 ETH hold。

### 3.2 权利金实谱（pre vs post）

**pre** = 2026-10-28→11-10（平静期，spot 74.3k）；**post** = 11-23→12-04
（崩盘后，spot 50.6k）。每格取 4–7d 或 15–30d 桶的中位 APR，距离 ±3%。

| regime | asset | term | d | APR | premium | IV | RV30 | IV/RV |
|---|---|---|---|---|---|---|---|---|
| pre | BTC | 4–7d | 10% | 7.3% | 0.10% | 52.8% | 36.8% | 1.44 |
| pre | BTC | 15–30d | 10% | 10.0% | 0.56% | 39.2% | 36.9% | 1.06 |
| pre | BTC | 15–30d | 20% | 2.4% | 0.11% | 53.2% | 36.7% | 1.45 |
| pre | ETH | 15–30d | 10% | 28.1% | 2.07% | 55.9% | 44.8% | 1.25 |
| pre | ETH | 15–30d | 20% | 11.2% | 0.82% | 66.2% | 44.8% | 1.48 |
| post | BTC | 4–7d | 10% | 99.8% | 1.59% | 106.9% | 58.3% | 1.83 |
| post | BTC | 15–30d | 10% | 74.9% | 4.30% | 92.4% | 58.3% | 1.58 |
| post | BTC | 15–30d | 20% | 42.1% | 2.42% | 107.0% | 58.3% | 1.83 |
| post | ETH | 15–30d | 10% | 68.2% | 3.92% | 87.6% | 57.7% | 1.52 |
| post | ETH | 15–30d | 20% | 37.1% | 2.13% | 102.0% | 57.7% | 1.77 |

**读法**：pre 的 BTC 10% 档 IV/RV 只有 1.06–1.45，报价 APR 7–10%，是「薄租」；
post 的 IV/RV 升到 1.5–2.8，报价 APR 40–100%，是「厚租」。**同一产品、同一距离，
两週内 APR 差 7–10 倍**——这不是同一笔生意。

### 3.3 历史行权概率与 ES

BTC，5y 无条件：

| h | d | p_exercise | loss_given | ES/term | ES_ann | breakeven APR |
|---|---|---|---|---|---|---|
| 7d | 10% | 6.03% | 4.93% | 0.297% | 15.5% | 15.5% |
| 7d | 15% | 1.73% | 6.79% | 0.117% | 6.1% | 6.1% |
| 7d | 20% | 0.78% | 6.10% | 0.048% | 2.5% | 2.5% |
| 7d | 25% | 0.33% | 6.44% | 0.022% | 1.1% | 1.1% |
| 30d | 10% | 20.24% | 9.34% | 1.890% | 23.0% | 23.0% |
| 30d | 15% | 12.21% | 8.79% | 1.074% | 13.1% | 13.1% |
| 30d | 20% | 7.41% | 7.28% | 0.539% | 6.6% | 6.6% |
| 30d | 25% | 3.79% | 5.47% | 0.207% | 2.5% | 2.5% |

ETH 更贵：30d 10% p=29.85%，ES_ann=45.4%；7d 10% p=10.83%，ES_ann=37.2%。
**「10% OTM」在 30d 不是深虚**：BTC 1/5 概率行权，ETH 约 3/10。

近期 regime 条件（BTC 30d）：down 10% p=21.4%/ES_ann 27.0%；below200 p=20.9%/
21.7%；crash p=20.6%/42.4%。**崩盘条件下 10% 档的 breakeven 升到 42.4%**；
15% 档 31.8%；20% 档 21.7%；25% 档 12.6%。ETH 30d crash 更狠：10% 79.3%，
15% 58.5%，20% 40.9%，25% 27.1%。

### 3.4 EV 表：pre 全负，post 全正

完整表：`data/ev_final.csv`。摘要：

| regime | cells | negative EV | median edge | median EV_APR |
|---|---|---|---|---|
| pre | 13 | **12** | **-7.5pp** | **-7.5%** |
| post | 15 | **0** | **+37.6pp** | **+37.6%** |

pre 的最好格是 ETH 7d 20% OTM（+2.3pp，n=3，噪声）；除此之外全负。
post 的最差格是 ETH 15–30d 25% OTM（+16.2pp），仍为正。

**但 post 的正 EV 是「崩盘 IV」给的，不是「产品结构」给的。** 用 crash 条件
breakeven 重算（`data/stress_ev.csv`）：

| asset | h | d | quoted APR | crash breakeven | edge | EV/term |
|---|---|---|---|---|---|---|
| BTC | 7d | 10% | 99.8% | 15.5% | +84.3pp | +1.34% |
| BTC | 7d | 20% | 63.3% | 0.4% | +62.9pp | +0.68% |
| BTC | 30d | 10% | 74.9% | 42.4% | +32.5pp | +1.86% |
| BTC | 30d | 20% | 42.1% | 21.7% | +20.3pp | +1.17% |
| ETH | 7d | 10% | 71.3% | 66.8% | +4.5pp | +0.07% |
| ETH | 30d | 10% | 68.2% | 79.3% | **-11.1pp** | **-0.65%** |
| ETH | 30d | 20% | 37.1% | 40.9% | **-3.8pp** | **-0.22%** |

**结论**：BTC post 报价即使按 crash 条件也正；ETH 30d 在 crash 条件下负。
但 crash 条件样本只有 194 个重叠 30d 窗口，独立事件约 2 个（2022、2026），
置信度极低；BTC 的正 edge 可能是「这次崩盘的路径」而非「一般规律」。

### 3.5 66k 案逐项：报价、期望、实结

11-10 12:55 最近可观测：S=74,298.5，K=66,000，d=**11.17%**，T=23.8d，
APR=7.8%，premium=0.509%。

- 5y 30d 10%/15% 插值：p=**18.34%**，loss_given=**9.21%**，
  ES30=1.697%，ES_term=1.347%。
- breakeven APR = **20.7%**；报价 7.8% → edge **-12.9pp**；
  EV_term = **-0.838%**（-12.9% APR）。
- 按实结 9.55% APR 重算：premium 0.648%，EV_term = **-0.699%**（-10.3% APR）。
- 实结：-22.31%（比 30d 历史平均损失更差，因为 spot 从 74.3k 跌到 50.9k，
  不是「平均崩盘路径」，是「继续崩」）。

**这条样本同时证明三件事**：①报价语义是 APR；②11.2% OTM 不是深虚；
③premium 覆盖率 2%，一次行权吞掉 40+ 次利息。**旧族的核心错误不是「选了坏标的」，
是「在 RV 37% 时把 11% OTM 当深虚卖」。**

### 3.6 对照组

| 策略 | 5y 年化 | 最大回撤 | 备注 |
|---|---|---|---|
| 纯 USDT Earn（OKX 3.5%） | 3.5% | ~0 | 无方向风险 |
| 纯 USDT Earn（Binance 7.56%） | 7.56% | ~0 | 0.0207%/day |
| 纯 BTC hold | **1.4%** | **-66.0%** | 5y 仅 1.07x |
| 纯 ETH hold | **-16.4%** | **-74.3%** | 5y 0.414x |
| DCD put 5y，pre 报价，20% cap，10% OTM | **1.27%**（BTC）/ **0.9%**（ETH） | -4.0%/-14.6% | 13/26 次行权；**输给 Earn** |
| DCD put 5y，post 报价（假设崩盘 IV 永久） | 21.6%（BTC）/10.3%（ETH） | -7.0%/-14.6% | 不可作为预测 |

**关键**：在真实可交易的 pre 报价下，5y DCD put 连 USDT Earn 都跑不过
（BTC 1.27% vs 3.5%；ETH 0.9% vs 3.5%）。post 报价的 21.6% 是「今天的 IV
穿越回 2022」的幻想，不是可复现收益。

### 3.7 压力测试：2022 熊 / 2026 崩 / 连续行权链

**2022 熊（pre 报价，7d put，20% cap，亏损即 reset）**：

| asset | d | 行权次数 | premium 累计 | 内在损失 | 覆盖率 | final NAV |
|---|---|---|---|---|---|---|
| BTC | 10% | 8 | 1.42% | 10.59% | **0.13x** | **0.936（-6.4%）** |
| BTC | 15% | 3 | 0.49% | 5.82% | 0.08x | 0.975（-2.5%） |
| ETH | 10% | 11 | 5.17% | 20.26% | **0.26x** | **0.875（-12.5%）** |
| ETH | 20% | 3 | 2.13% | 5.36% | 0.40x | 0.996（-0.4%） |

**regime 闸的效果**（同一 2022 窗，spot<MA200 或 30d 收益 ≤-10% 即跳过）：

| asset | d | 无闸 final | 有闸 final | 行权次数 | 跳过周数 |
|---|---|---|---|---|---|
| BTC | 10% | 0.936 | **0.971** | 8→3 | 36/53 |
| ETH | 10% | 0.875 | **0.993** | 11→2 | 37/53 |

闸把 ETH 从 -12.5% 拉回 -0.7%，BTC 从 -6.4% 拉到 -2.9%；但仍输给 Earn 3.5%。
**闸是止血带，不是收益源。**

**2026 崩（9-01→12-03）**：BTC 10% OTM pre 报价只被行权 1 次，final 1.000；
ETH 2 次，final 1.000。post 报价下 BTC 1.047、ETH 1.022。**单次崩盘样本太小，
不能用来证明策略——同一窗口的 66k 单亏 -22.31%，就是「路径依赖」的反例。**

**连续行权链（深熊）**：2022 BTC 10% OTM 在 100% cap 下 8 次行权、MDD -20.2%；
ETH 11 次、MDD -62.4%（post 报价）/-70.0%（hold 到期末）。20% cap 把 MDD
压到 -4.0%/-14.6%，但收益也压到 0.9–1.3%/y。**「小仓位」能活，但活不过 Earn。**

### 3.8 结论：波动率收割悖论

1. **平静期报价低于 breakeven**：pre 13 格 12 负，median -7.5pp。这不是「市场
   偶尔给薄」，是「平静期 IV/RV 1.06–1.48，卖方拿不到风险补偿」。
2. **崩盘期报价高于 breakeven**：post 15 格全正，median +37.6pp。但这是
   「崩盘后 IV 92–164%」的厚租，且 regime 闸禁止在此时卖 put。
3. **两者不可兼得**：要拿厚租就必须在崩盘中卖（违反闸）；要遵守闸就只能在
   平静期卖（薄租，负 EV）。**这就是族的结构性死结。**
4. **唯一的破局可能**：证明「平静期也能拿到 ≥1.5× breakeven 的报价」。
   当前数据没有这个证据；pre 报价全部低于 breakeven。**在拿到这个证据前，
   族不入 live 谱。**

---

## 4. 纪律预研：机读草案

完整机读草案：`data/discipline.yaml`（schema `o.dcd.discipline/v1`，22 个顶层键，
11 道闸，14 条失败方式）。以下是人类可读摘要；**以 YAML 为准**。

### 4.1 三戒

**戒一：strike 深度（G4/G5）**

```
d_min = max(0.15, 1.75 × rv_30d × sqrt(T/365))
d_max = 0.30
p_exercise(5y, unconditional) <= 0.10
```

- 66k（d=0.112，RV=0.369，T=23.8）→ d_min=0.166 → **拒**。
- 当前 RV 58%：7d d_min=max(0.15, 0.140)=15%；30d d_min=max(0.15,0.290)=29%
  → 30d 只能做 30% OTM（超出 25% 档，等于不做）。**高波动自动缩短期限/加深行权价。**
- p_exercise ≤10% 把 30d 10%（20.2%）、15%（12.2%）挡掉，只留 20%（7.4%）
  和 25%（3.8%）。

**戒二：仓位上限（G7）**

| 项 | 上限 | 理由 |
|---|---|---|
| 单笔 | min(2% NAV, 500 USDT) | 单次 20% 行权损失 ≤0.4% NAV |
| 全族 put 名义 | 15% NAV | 极端同时行权损失 ~3% NAV |
| 单标的 | 10% NAV | 防 BTC/ETH 双杀 |
| 单到期日 | 8% NAV | 防同日集中结算 |
| 行权后 BTC 库存 | 20% NAV | 防接刀链把整簿变 BTC |
| 风险闸总敞口 | 60% NAV | 与现有 death-gradient 兼容 |

**戒三：regime 禁售（G2）**

```
ban if: spot < MA200
     or ret_30d <= -10%
     or rv_30d >= 80%
     or dd_90d <= -20%
```

- 当前 BTC：spot 50,597.8，MA200 -28.9%，30d -37.0%，RV30 58.3%，90d 回撤
  约 -40% → **四条中三条触发，禁售**。
- 复入：四条全清连续 3 个日收盘；复入首单 50% 上限；连续 4 周无 assignment
  才恢复 100%。
- call 侧另闸：spot≥MA200 且 RV30<60%；只做 covered call，strike≥assignment
  strike。

### 4.2 premium floor（G6）

```
required_apr = max(3 × earn_apy, 1.5 × breakeven_apr)
premium_pct >= 0.30%
```

- 66k：required=max(10.5%, 31.1%)=31.1% vs 7.8% → **拒**。
- post BTC 30d 10%：required=max(10.5%, 34.5%)=34.5% vs 74.9% → 过。
- post ETH 30d 25%：required=max(10.5%, 16.3%)=16.3% vs 27.1% → 过（但 crash
  条件 breakeven 27.1% → 实际刚好打平；这也是 ETH 30d 的弱点）。

### 4.3 行权后状态机（防马丁格尔）

```
SHORT_PUT --assignment--> ASSIGNED
  ASSIGNED: 停止同标的新 put 30d；assigned BTC 计入 20% NAV cap
  ASSIGNED --(<=20% NAV)--> COVERED_CALL
     只允许 strike>=assignment_strike 且 d>=10% 且 T<=30d 的 covered call
  ASSIGNED --(>20% NAV)--> COOLDOWN
     市价卖出超额 BTC 至 20% NAV；实现亏损入 family sleeve
  COOLDOWN --(30d + G2 clear)--> FLAT
禁止：加卖更虚 put 摊平；杠杆扩容量；roll-to-avoid-recognition；
     把 put 当方向抄底（strike 必须是愿意长期持有的价格）。
```

### 4.4 止损/停族（S1–S6）

- 连续 2 次 assignment → 停 30d。
- family 90d 实现亏损 ≥2% NAV → 停族。
- premium coverage <0.50（90d）→ 停族。
- 单次 assignment 损失 ≥2% NAV → 停族。
- family sleeve 回撤 ≥5% NAV → 只可减仓。
- 6 个月净收益 < Earn 基准 → **retire，族不入谱**。

### 4.5 失败方式全表（14 条，YAML §8）

| id | 触发 | 机理 | 实证 | 防点 |
|---|---|---|---|---|
| F1 深熊连续行权 | 10–15% OTM 周度连行 | premium 0.1–0.4% vs 单次亏 5–20% | 2022 BTC 8 次/-6.4%；ETH 11 次/-12.5%；覆盖 0.13x/0.26x | G2+G4+S1 |
| F2 跳空 | 周末/隔夜 gap | 到期前无法止损 | BTC 1d -17.2%、7d -33.3%；ETH 1d -20.4%、7d -38.3% | 短期限+2% 单笔+20% 库存 cap |
| F3 vol regime flip | IV 39%→92–107% | 薄租锁定，spot 重定价 | pre 10.0%→post 74.9% APR | G6 用 breakeven；G2 高 vol 禁卖 |
| F4 venue/product | 下架/提前终止/结算币变 | 无二级平仓 | MANAGE-151 误判；SFP 不入 positions | product_state=live；结算 SLA；单 venue≤10% |
| F5 quote blindness | 采集断更 | 按陈旧价下单 | 11-10→11-23 断 12 天 | quote ≤10min；heartbeat≤30min；stale=deny |
| F6 ghost exposure | pre-epoch 单补建 | 幽灵敞口锁 death-gradient | Binance $1,799；11-30 全拒 open | pre-epoch 作废；order-history 对平 |
| F7 bookkeeping bypass | 手工执行绕过 | NAV/风险闸失真 | ETH 10U 手工单 11-22 才补账 | 1h 记账 SLA；未入账=deny |
| F8 model error | BS RN 概率 vs 历史频率 | IV>>RV 时 RN 低估行权 | 66k RN_p≈0% vs hist 20.2% | G5 用历史；压力用 regime；两口径披露 |
| F9 silent stop | 权限/迁移失败 | 臂停无感知 | #9519 17 连败；12 天断更 | heartbeat+freshness esc；停臂升件 |
| F10 martingale | 行权后加卖摊平 | 尾部一次爆仓 | ETH 100% cap MDD -62.4% | 状态机禁止；S1/S4 |
| F11 call upside | covered call 卖飞 | 机会成本无上限 | BTC call 30d 10% p=25.6% | 只做 covered；strike≥assignment |
| F12 capacity | 产品薄/名义小 | 无法滚动/滑点 | 真单 10U/50U | 单笔≤500U；total≤15%；不假设可滚动 |
| F13 stablecoin/venue | 脱锚/冻结 | 计价与托管同时失效 | 行业先例，非本仓实证 | venue 分散；单 venue≤10% |
| F14 tax/regulatory | 税务/合规变化 | 结算换币应税 | 无本仓实证 | 记录完整；单独立项 |

---

## 5. 判决与后续

### 5.1 判负依据（旧配置）

1. **真实样本负**：2 笔真 put，合计 -11.128 / 60 = **-18.55%**；66k 单笔 -22.31%。
2. **pre 报价全负**：13 格 12 负，median -7.5pp；5y 回测输给 USDT Earn
   （BTC 1.27% vs 3.5%；ETH 0.9% vs 3.5%）。
3. **2022 链负**：20% cap 下 BTC -6.4%、ETH -12.5%；premium 覆盖率 0.13x/0.26x。
4. **正 EV 只在禁售区**：post 15 格全正，但 regime 四条中三条触发；要拿正 EV
   必须违反纪律，而 2022 链证明违反纪律的代价。

### 5.2 什么条件下重研（可证伪）

1. **平静期厚保费**：regime 复入（spot≥MA200、30d>-10%、RV<80%、90d 回撤>-20%）
   后，同档（30d 20–25% OTM 或 7d 10–15% OTM）报价仍 ≥1.5× breakeven，
   连续 20 个交易日。**这是唯一能打破悖论的证据。**
2. **容量实测**：单产品可成交 ≥$500、滑点 <10bps、到期可滚动；否则只算
   「小票实验」，不能算收入面。
3. **paper 毕业**：≥30 笔结算或 90 天，net > Earn+2pp，MDD <3% NAV，
   覆盖 calm+crash 两个 regime。
4. **结算/簿记零洞**：dcd_settle SLA 24h、ghost=0、手工单 1h 入账。

### 5.3 未决问题

- DCD 单产品深度/最大可成交名义未实测；报价行数 ≠ 容量。
- 5y 只有 2 个独立崩盘事件（2022、2026），crash 条件频率有效样本 <5。
- call 侧的 BTC 机会成本未做完整 NAV 口径回测。
- OKX/Binance 提前终止条款、结算价源未做法律级核对。
- 税/合规未评估。

### 5.4 建议的下一步（非本票施工）

- **不**恢复 dcd_put/dcd_call live 模板；保持 `enabled=false`，残仓到期结算。
- 若要继续研究：立 **paper-only probe**，用 `discipline.yaml` 的 G2/G4/G6/G7，
  记录每次「如果下单会怎样」的影子账；重点观察 regime 复入后的报价是否仍厚。
- 把本票的 66k 案、2022 链、premium 覆盖率写进经济经验库条目
  （建议 slug：`dcd-shallow-otm-premium-coverage-2pct`），防后人重复交学费。

---

## 6. 证据清单

| 文件 | 内容 | 行数 |
|---|---|---|
| `data/ev_final.csv` | pre/post × BTC/ETH × 7/30d × 10/15/20/25% 的 APR、premium、p、ES、breakeven、edge、IV/RV | 28 |
| `data/exercise_stats.csv` | 5y 历史行权概率/ES，含 all/down/up/crash/below200/above200 | 392 |
| `data/premium_surface.csv` | 12-04 当前 put/call 权利金曲面（1d–>90d × 10–25%） | 45 |
| `data/stress_ev.csv` | post 报价 × down/below200/crash 条件 breakeven | 45 |
| `data/stress_chain.csv` | 2022/2026/5y × 距离 × 报价 regime × cap × reset/hold 链模拟 | 216 |
| `data/regime_filter.csv` | 2022/2026/5y 有闸/无闸对比 | 21 |
| `data/call_surface.csv` | 当前 call 侧 APR/p/breakeven | 16 |
| `data/iv_table.csv` | pre/post 30d 代表档 IV vs RV | 16 |
| `data/dcd_case_ledger.csv` | 3 张 venue 真单 + 4 张 Binance 史单 + 合计 | 8 |
| `data/dcd_timeline.csv` | 20 个关键考古事件（含 ops_event id） | 20 |
| `data/discipline.yaml` | 机读纪律草案（11 闸/14 失败方式） | — |
| `data/scripts/` | 生成上述表的 Python（`final_tables2.py`、`stress_ev.py`、`stress_chain.py`、`regime_filter.py`、`call_quant.py`、`surface_regime.py`、`iv_analysis2.py`；`quant_legacy.py` 为早期合并脚本） | — |
| `data/MANIFEST.sha256` | 数据文件哈希 | — |

**复现口径**（原始数据不随档，按 SQL/API 可重建）：

- `md_dcd_product`：`scripts/fin_ro.sh --csv -c "SELECT ts,product_id,uly,direction,strike,expiry,annualized_yield,spot FROM md_dcd_product WHERE venue='okx' AND uly IN ('BTC-USD','ETH-USD') AND direction='P' AND product_id LIKE '%-USDT-%' AND spot>1000 AND ts>=... AND ts<... ORDER BY ts"`。
- 1D K 线：OKX `GET /api/v5/market/history-candles?instId=BTC-USDT&bar=1D&limit=100`（需 `User-Agent`；`data/scripts/quant_legacy.py` 内含 `fetch_klines` 逻辑）。
- `ops_event`：`FIN_PG_RO_DSN` 只读；dcd 关键字 `dcd|vol_sell|option|66000|11594773|11401353`，
  排除 `dcd_quote_surface|dispatch_starved|ledger_diff|position_risk_audit|self_state|btc_disp_compare|opp_surface` 噪声。
- 真单/现金流：`fin_execution`/`fin_position`/`fin_cashflow`（`FIN_PG_RO_DSN`）。

---

## 7. 附：关键口径备忘

- `annualized_yield` = 小数 APR；`premium_pct = APR×T/365×100`。66k 校准：
  0.078 → 0.509%；实结 0.648%/24.8d = 9.55% APR。
- 66k 结算：0.00075758 BTC 本金 + 0.00000491 BTC 息 = 0.00076249 BTC ×
  50,946.8944 = $38.846；P&L -$11.154（-22.31%）。
- 期权/结构单不进入标准 `/account/positions`；venue 权威面是
  `GET /finance/sfp/dcd/order-history`（`state=LIVE/SETTLED`，带 `settleSz/settlePx/yieldSz`）。
- `fin_cashflow` 用 `amount`/`ts`/`occurred_at`/`account_id`；无 `note`/`ref`。
- 本票零交易零下单；本文所有「建议」是研究结论，不是施工指令。
