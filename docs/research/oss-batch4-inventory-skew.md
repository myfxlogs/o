# 开源借鉴批次4：Hummingbot 库存管理机制读码实证 × O 网格适配提案

工单 O-54604（波次二 E 线首张正式研究票）。纯研究件——读码实证+机制
提取+适配提案，零码改零交易。读码纪律同批次3：全部结论注源码
文件+行号锚，零售默认参数不引为证据。

## 0. 取证声明

- 源码：`hummingbot/hummingbot` @ `3351adad0a09f6a57a202219d3e52fe794672421`
  （master HEAD，VERSION=2.18.0，blobless sparse clone 取证 2026-12-03）。
- 行号锚基于上述 commit；仓路径省略 `hummingbot/` 前缀处从仓根计
  （`controllers/`、`scripts/` 在仓根非包内——spec 锚
  `hummingbot/controllers/generic/grid_strike.py` 实际位
  `controllers/generic/grid_strike.py`）。
- O 侧实盘数据：`fin_bot_equity_snap`（ro DSN 实查）——3×BTC-USDT
  venue 原生 grid bot，2026-11-20~12-02 共 3984 快照行（~5min 拍），
  各投入 $100，带宽 bot1 实测 maxPx=70658.7/minPx=53276.2
  （runPx=61555.9，±14%）、gridNum=63。

## 1. 机制规格书（读码提取精确语义）

### 1.1 Inventory Skew v2 —— PMM Mister（现役，StrategyV2 框架）

`controllers/generic/pmm_mister.py`（81.1K，V2.5.0 起现役 PMM 控制器）。

**库存度量**：`positions_held`（executor_orchestrator.py:234 每控制器
聚合桶）→ `PositionSummary`（executors/data_types.py:57-72：amount/
side/breakeven_price/unrealized_pnl/realized_pnl/cum_fees）→
`current_base_pct = |position_held.amount_quote| / total_amount_quote`
（pmm_mister.py:851，amount_quote=amount×breakeven_price，data_types.py:67-69）。

**参数带**（pmm_mister.py:35-37,66）：`target_base_pct=0.5`、
`min_base_pct=0.3`、`max_base_pct=0.7`、`min_skew=1.0`——注意
`min_skew` 缺省 **1.0=功能关**：clamp 式
`max(min(x,1.0),min_skew)` 在 min_skew=1 时恒等 1.0，须显式调低
（如 0.2）才启用——零售默认参数实证，阈值不可引为证据。

**skew 公式**（pmm_mister.py:885-899，`_update_position_state` 内）：

```
LONG:  buy_skew  = (max_pct − cur) / (max_pct − min_pct)
       sell_skew = (cur − min_pct) / (max_pct − min_pct)
SHORT: 镜像对调（sell 高位/买低位语义反向，注释 889-895 明写）
clamp: skew ∈ [min_skew, 1.0]；max_pct ≤ min_pct → 双 1.0（带非法退化）
```

**关键语义——缩放阻尼非零和转移**：两侧 skew 各自独立乘
[min_skew,1]，不归一化互补。带 [0.3,0.7] 对称时目标点 cur=0.5 处
buy_skew=sell_skew=0.5（双侧同缩）；cur→min 时 buy→1.0/sell→min_skew，
cur→max 时反向。净效果=偏离越远，回归侧满幅+累积侧压到地板→成交
失衡驱动库存均值回归。**与 v1 零和形本质不同**（见 1.2）。

**挂单量再加权应用点**（pmm_mister.py:943-949，`create_actions_proposal`）：

```
amount = quantize_order_amount( (amount_quote / price) * skew )
```

层价（`reference_price×(1∓spread×spread_multiplier)`）、档距、层数全
不动——skew 只缩放每层挂单量，软节流不硬阻塞（amount 量化为 0 才 skip）。

**配套硬闸**（与 skew 正交的独立层）：
- `_get_executable_levels`（pmm_mister.py:1007-1055）：`cur<min_base_pct`
  →只执行累积侧层；`cur>max_base_pct`→只执行回归侧层（硬侧闸）；
- 阻塞条件（pmm_mister.py:663-700）：active_not_trading /
  max_active_executors_by_level=4 / per-side cooldown /
  price_distance_tolerance（`0.05%×tolerance_scaling^level`，
  pmm_mister.py:204-206）/ 仓位越界；
- `position_profit_protection`（pmm_mister.py:955-965 + 阻塞段
  ~695-700）：回归侧挂单在不利价整侧跳过——LONG 卖价<breakeven、
  SHORT 买价>breakeven 时不实现亏损（回归侧保护闸，config flag 默认关）。

### 1.2 Inventory Skew v1 —— pure_market_making（旧策略，已被 v2 取代）

`hummingbot/strategy/pure_market_making/inventory_skew_calculator.pyx:31-57`：

```
total = base×price + quote
range_value = min(base_asset_range×price, total×0.5)   # 容忍带封顶 50%
target_value = total × target_base_asset_ratio
left/right limit = target ∓ range_value
bid_adjustment = interp 库存值于 [left_limit,target]→[0,0.5] / [target,right]→[0.5,1]
               再映射 [0,0.5]→[2.0,1.0]（库存低于目标 bid 放大至 2×）
ask_adjustment = 2.0 − bid_adjustment                    # 零和：bid+ask=2 恒定
```

v1=**零和转移形**（bid/ask 调整系数和恒 2），v2=**缩放阻尼形**
（两侧独立 [min_skew,1]）。现役代码全在 v2 形；v1 仅存于老
pure_market_making 策略包（`.pyx` Cython 实现）。

### 1.3 GridStrike V2 + GridExecutor —— 逐层 executor 网格

`controllers/generic/grid_strike.py`（194 行薄控制器）+
`hummingbot/strategy_v2/executors/grid_executor/`（data_types.py 123
行 + grid_executor.py 958 行）。

**控制器层**（grid_strike.py:79-105）：`determine_executor_actions`
——无 active executor ∧ `mid_price ∈ [start_price,end_price]`
（is_inside_bounds :76-77）→ `CreateExecutorAction(GridExecutorConfig)`；
出界不干预。区间参数 `is_updatable=True`（:30-32）=边界可热更但
**无内建趋势跟踪**——「顺移」语义=executor 三重障碍自闭+回界同区间
重建+外部热更边界，非引擎内建（对 spec「趋势市顺移」表述的实证修正，
见 §6）。MultiGridStrike（multi_grid_strike.py:120-177）=多区间并行
变体：grid_id→level_id 映射、config hash 变更→StopExecutorAction 摘除。

**层生成**（grid_executor.py:121-198 `_generate_grid_levels`）：
量化感知——min_notional×1.05 安全边、min_base_amount_increment 向上
取整、`n_levels=min(总额/最小层额, 区间宽/最小步距)`、算术线性分布
`Distributions.linear`、层额 `total_amount_quote/(price×n_levels)` 向
下量化。每层 `GridLevel{id,price,amount_quote,take_profit,side,
open_order_type,take_profit_order_type}`（data_types.py:86-97）。

**逐层状态机**（data_types.py:78-123）：
`NOT_ACTIVE→OPEN_ORDER_PLACED→OPEN_ORDER_FILLED→CLOSE_ORDER_PLACED
→COMPLETE→reset→NOT_ACTIVE`——**层可循环复用**（网格本体=层状态机
空转），非一次性仓位。

**双边单形态**：每层=「开仓限价单（config.side 方向）+止盈限价单
（反向，price×(1±take_profit)，BUY 侧 TP=layer.price×(1+tp)
:419-420）」；open 价取 BestBid/Ask 侧、close 取对侧（:51-53）；
`coerce_tp_to_step` 时层 TP=max(grid_step,cfg.take_profit)（:178）。

**下单节流**（grid_executor.py:487-500,555-567）：
`order_frequency` 时间闸+`max_open_orders` 并发帽+
`max_orders_per_batch` 批上限+`activation_bounds` 活性带过滤+
`_sort_levels_by_proximity`（距 mid 最近优先）——非全层常驻挂单，
近价层优先补。

**穿越保护**（:422-445,447-476）：层价已越过当前盘口最优价时，
挂单价贴 `safe_extra_spread`（默认 0.01%）让价保证 maker 语义可成；
`deduct_base_fees` 时平仓量扣开仓手续费（:454-456）。

**executor 级三重障碍**（`control_triple_barrier` :569-591，序）：
`stop_loss`（position_pnl_pct≤−sl）→ `limit_price`（mid 出界
stop-out，`keep_position` 可选留仓）→ `is_expired`（time_limit TTL）
→ `trailing_stop`（激活价+delta 回撤）→ `take_profit`（mid 越过
end_price 全区间达成）。层级 TP/SL 在 `TripleBarrierConfig`
（position_executor/data_types.py:32-54：stop_loss/take_profit/
time_limit/trailing_stop/open|tp|sl|ttl order_type 五路）。

**关仓与移交**（:639-663,314-360）：`place_close_order_and_cancel_
open_orders`——撤全开单→市价单平 `position_size_base`→SHUTTING_DOWN；
`POSITION_HOLD` 时 OPEN_ORDER_FILLED/CLOSE_ORDER_PLACED 残仓记
`_held_position_orders` 移交 positions_held（:323-336）——executor
死、仓位活，组合层（skew/全局屏障）接管。

### 1.4 PositionsHeld/PositionSummary —— 仓位账聚合层

`executor_orchestrator.py:234`（`positions_held[controller_id]` 桶）+
`:318,367`（executor `close_type=POSITION_HOLD` 时 `_held_position_orders`
→ `PositionHold` 聚合）+ `store_all_positions`（:473-508 持久化+
清桶）。`PositionSummary`（executors/data_types.py:57-72）：
connector/pair/volume_traded_quote/side/amount/breakeven_price/
unrealized_pnl/realized_pnl/cum_fees + `amount_quote`/`global_pnl_quote`
派生属性。**skew 的全部输入=这一本仓位账**——executor 死活不影响
库存感知连续性。

### 1.5 PMM Mister 逐层 executor 生命周期管理

pmm_mister 的「层」与 GridExecutor 不同构：非固定价网格而是
**spread 阶梯**——`buy_spreads`/`sell_spreads` 列表=相对 reference_price
的价差阶梯（`level_id=buy_i/sell_i`），每层一个 `PositionExecutor`
（entry_price=ref×(1∓spread×spread_multiplier)，TripleBarrier=
TP/SL/TTL/trailing）——见 `get_executor_config`（pmm_mister.py:1085-
1097 附近）与 `create_actions_proposal`（:920-980）。

每拍 `_compute_executor_analysis`（:586-830）单遍产六类分析：
- 按 level_id 归组 executors（active_not_trading/active_trading 分桶）；
- 六类阻塞条件：active_not_trading / max_active_executors_by_level=4 /
  cooldown（open_order_last_update+60s）/ price_distance_tolerance
  （`0.05%×1.2^level` 几何放宽）/ 仓位越界（min/max_base_pct）/
  position_profit_protection；
- `levels_to_execute`=_get_executable_levels（:1007-1055，仓位感知
  单侧过滤）；
- `executors_to_refresh`（:721-760）：非交易中 executor 年龄>
  `executor_refresh_time`(30s) ∨ entry_price 距理论价偏差>
  `refresh_tolerance×1.2^level` → `StopExecutorAction(keep_position=
  True)`→同 level_id 原位重建（:989-994）——**挂单跟价重锚**；
- `executors_to_effectivize`（:776-810）：已成交未平仓（is_trading）
  executor 挂起>buy/sell_position_effectivization_time(120s) →
  `StopExecutorAction(keep_position=True)`（:996-999）→残仓转
  positions_held 由 skew/全局屏障接管——**「层不永久套牢」的实现点**：
  executor 生命周期截止，仓位风险移交组合层；
- `stop_actions_proposal`（:986-999）只发 keep_position=True 的停——
  PMM 层仓从不被 executor 层市价强平（强平归全局 TP/SL）。

**全局 TP/SL 两相位**（`_check_global_tp_sl` :392-535）：
unrealized_pnl_pct 越 `global_take_profit`(3%)/`global_stop_loss`(5%)
且 current_base_pct 过激活阈（`global_tp_activation_from`/
`global_sl_activation_from` 选 min_base/target_base/max_base 档）→
Phase1 `StopExecutorAction(keep_position=True)` 停全部 executor→
Phase2 **直读交易所仓位**（`_get_exchange_position` :368-392，绕
overchestrator positions_held 延迟）→ `OrderExecutorConfig` 市价
reduceOnly close（level_id='global_close'）→3 次失败 abort+冷却+
仓位侧翻转检测 abort（:445-460）。

## 2. O 网格差异表

O 现状锚：`internal/trading/okxgrid/`——OKX venue 原生 grid bot
（`tradingBot/grid/order-algo`），O 管选参（gridfit 判词卡
band_lo/band_hi/n_lines/capital）→拉起→5min 快照
（fin_bot_equity_snap）→判决环 verdict.go（平/加/收）→拔线；
`grid_cfd`=影子评估臂（exness 1D 回放→fin_opp_eval，无执行面）；
库存管理=**零**（Details.curBaseSz/curQuoteSz 只读入快照无任何消费，
grep 全包零 inventory/skew 引用实证）。

| # | 机制面 | Hummingbot | O 现状 | 差距定性 |
|---|--------|-----------|--------|---------|
| 1 | 库存度量 | positions_held→current_base_pct 实时连续（pmm_mister.py:851） | curBaseSz 只读快照、无目标比例概念 | 无库存锚 |
| 2 | 偏离响应 | skew 软缩放[min_skew,1]+min/max 硬侧闸（:885-899,:1007-1055） | 无 | 浮亏无界累积（实盘实证见§4） |
| 3 | 逐层生命周期 | GridLevel 五态循环+PositionExecutor TripleBarrier（TP/SL/TTL/trailing）+refresh/effectivize 移交 | venue 引擎内部黑盒——层不可见不可控 | 层管理整体缺位 |
| 4 | 趋势适应 | 出界三重障碍自闭+回界重建+边界 is_updatable 热更 | band 静态至拔线；判决环无区间顺移 | 趋势市原地挨打 |
| 5 | 回归侧保护 | position_profit_protection 不利价阻塞（:955-965） | 无 | 浮亏实现无闸 |
| 6 | 全局仓位屏障 | global TP/SL 两相位+直读交易所仓（:392-535） | verdict 平判=age×pnl 窗口制非仓位制 | 判据轴不同 |
| 7 | 节流防抖 | per-side cooldown+price_distance 几何容差+order_frequency | snapshot 5min 被动+判决阈值 | 无主动节流 |
| 8 | 仓位账 | positions_held 聚合连续（executor 死仓位活） | fin_bot_equity_snap 快照+fin_position 族 | 颗粒度相当、消费为零 |
| 9 | 网格本体 | 逐层限价单双边（maker 双边） | venue algo 引擎（内部机制不可见） | 执行所有权不同——skew 无法进 venue 挂单量 |

差异表 9 行。核心结构性差距=**执行所有权**：HB 自建执行面，skew/
层管理都落在自家下单路径；O 现役网格=venue 原生 bot，引擎内部
挂单量不可触——skew 语义在 O 的可落点不在挂单层（详见§3）。

## 3. 适配提案（设计草案——不施工，落地归审计+后续票）

**硬约束**：OKX `tradingBot/grid/order-algo` 参数面（okxgrid.go:36-44
LaunchReq 实证）无库存目标/skew 参数——venue 引擎内部挂单量 O 不可
再加权。skew 在 O 的可落点=**决策层+参数层**，非挂单层。

### 3.1 决策层 skew 代理（可落地·零新执行面）

verdict.go 判决环加库存偏离维度（等价 HB 硬侧闸的 O 形态——venue
bot 不可分侧，只能整体处置）：

- 度量：`details.curBaseSz×details.runPx`=基币库存市值 vs
  `investment×target_base_pct`→dev_t；
- 响应（分级，非 HB 连续 skew 的离散化）：
  - dev∈带内：现状判据不动；
  - dev>max：收紧 scale 判据（禁加仓方向=禁「加」判）+收割阈下调
    （grid_profit 达标即收——回收 quote 稀释 base 占比）；
  - dev 极端（如 >2×band）：提前平判候选（库存浮亏实现闸）。
- 参数化候选（app_config fin 域，键名待施工票定）：
  `grid.inventory.target_base_pct` / `grid.inventory.band_pct` /
  `grid.inventory.action`{observe|tighten|flatten}——observe 档先行
  只记账不动作（与 O 惯例「先影子后生效」同律）。

### 3.2 参数层兜底（大偏离专用）

dev 极端时 `Stop(stopType=1 回收形)+带修正参数重拉`——撤单重建成本+
滑点，只作 >2×band 的兜底档，不作常规手段（HB 也无此形——其层管理
细粒度远优于 venue bot 重建）。

### 3.3 执行层远期位（grid_cfd 自建执行臂落地时）

若未来 CFD/自建网格 executor 立项，HB 机制规格书可直接映射：
- skew→下单适配器挂单量再加权 `(quote/price)×skew(dev)`，
  skew∈[min_skew,1] 缩放阻尼形（v2 形非 v1 零和形——v1 已废）；
- 硬侧闸→偏离带外单侧禁发；
- 层生命周期→每层仓位独立 TP/SL/TTL（TripleBarrierConfig 五路语义
  可移植为 O 的判决字段）；
- positions_held→O 的 fin_position/fin_bot_order 账已具备等价物，
  缺的只是「库存→挂单量」的消费边。

### 3.4 与 regime 观察窗的关系

skew 是连续反馈（每拍 dev→系数）；O regime 观察窗是离散状态
（趋势/震荡分类）。提案=**两轴正交不合并**：skew 连续层管库存回归
（任何 regime 下都该回锚），regime 状态管网格存亡（趋势市考虑
停网格/顺移——HB 同样无内建顺移，顺移归部署层）。skew 在趋势市的
失效模式=回归侧持续被趋势碾压——此时 regime 窗应先行裁网格，
skew 只是库存层保险丝非趋势预测器。

## 4. 可证伪 EV 公式 + 11 天实盘反推设计

### 4.1 机制收益结构

skew 非免费午餐，tradeoff 两轴：
- **收益轴**：库存浮亏收敛——float_t=(mark−vwap_entry)×base_t，
  |dev| 收敛→浮亏期望损失界收窄；
- **成本轴**：回归侧成交占比上升→网格捕获率（套利次数/单位时间）
  下降+趋势延续段回归侧加速亏损+额外换手费。

形式化（per bot）：

```
I_t   = curBaseSz_t × P_t            # 基币库存市值 USD
T     = investment × target_base_pct # 库存目标
dev_t = (I_t − T) / T

EV_skew(τ) = E[∫₀^τ float_avoided dt]          # 收敛收益：|dev| 轨迹改善
           − E[∫₀^τ capture_loss dt]           # 网格捕获损失：skew 压缩累积侧量→成交率↓
           − E[Δfees]                          # 回归侧放量额外费
           − E[trend_whipsaw]                  # 趋势段回归侧被碾损失（不可对冲项）

收敛项上界 ≈ band_halfwidth × inventory_cap × (1 − e^{−λτ})
λ = skew_gain × fill_intensity × step_density / volatility
capture_loss ≈ grid_APR × exposure_time × skew_damp_factor(dev)
```

### 4.2 实盘数据锚（fin_bot_equity_snap 实查）

bot1（BTC-USDT，$100 投入，63 档，带宽 53276~70658/61556=±14%）
日均快照（2026-11-20~12-02，13 天）：

```
date        base_usd  float_pnl  grid_pnl  total_pnl
11-20         68.7      −2.55      +0.04      −2.50
11-21         69.6      −2.77      +0.19      −2.58
11-22         61.1      −1.19      +0.32      −0.87
11-23         53.9      −0.06      +0.46      +0.40
11-24         61.9      −1.32      +0.61      −0.70
11-25         67.7      −2.34      +0.73      −1.61
11-26         59.2      −0.81      +0.87      +0.06
11-27         58.2      −0.71      +0.94      +0.23
11-28         66.0      −1.97      +1.00      −0.97
11-29         66.2      −2.05      +1.05      −1.00
11-30         66.5      −2.10      +1.15      −0.95
12-01         59.9      −0.97      +1.28      +0.30
12-02         64.4      −1.63      +1.32      −0.30
```

实证病灶定量：base 库存占比 54%~70%（target=50% 时 dev +8%~+40%，
多日贴/超 max_base 0.7 类比带缘）；grid_profit 单调 +0.04→+1.32
（+0.10/d 净额）但 float_pnl 振幅 −0.06~−2.77——**total_pnl 13 天
9 日为负**，「网格利吃光库存浮亏」模式成立（累计 gp=+8.86 vs
累计 fp≈−19.6 区间振荡）。

### 4.3 反事实回放设计（可证伪）

数据粒度=5min 快照（curBaseSz+float/grid pnl 可逐快照读，sub-order
面在案但快照已够日级反推）：

1. **库存轨迹重建**：`I_t=curBaseSz_t×runPx_t`→dev_t 序列（target
   取 0.5 对照 HB 缺省带，参数自扫不引零售值）；
2. **skew 反事实**：成交失衡代理——快照间 ΔI_t 归因于网格买卖不平衡
   +mark 重估；假设 skew 把「累积侧」成交率按系数 s(dev)∈[min_skew,1]
   缩放、「回归侧」保持 1.0（HB v2 形），重放 dev 轨迹→收敛路径；
3. **EV 实算**：`EV=Σ(float_avoided)−Σ(grid_profit_forgone)−Δfees`，
   forgone 用 skew 压缩侧的成交率折减×grid_ARP 率估；
4. **证伪线**（预先钉死防事后合理化）：
   - 若反事实 total_pnl ≤ 实盘 → **机制对 O 场景证伪**（venue bot
     粒度下 skew 收益不抵捕获损失）→提案降级为「仅 observe 档」；
   - 若收敛项显著但全期 EV≈0 → skew 只配当保险丝（observe+tighten，
     不配 flatten）；
   - 若 EV>0 且 λτ 收敛在 7d 内 → 提案升级执行层讨论（自建臂立项
     输入）。
5. **诚实边界**：5min 快照重建不了逐笔成交——ΔI 分解有 mark 噪声；
   反事实是**一阶近似**（假设 skew 不改变成交价格只改变成交比），
   结论置信度=方向性非点值；精确验证须待自建执行臂或 venue bot
   参数面扩展。

## 5. 不搬清单（如实——批次3 先例：不搬和搬同等重要）

| # | 不搬件 | 理由 |
|---|--------|------|
| 1 | Executor 框架整体（executor_orchestrator 839 行+executor_base 500 行+DB 持久化+MQTT） | O 网格执行面=venue 原生 bot，引擎外自建 executor 框架成本远超收益；O 已有 fin_bot_order/fin_position 账+verdict 判决环等价骨架，搬框架=重复造轮且接口形不同（O 是 Go+PG+ops_event 账非 Python+SQLite+MQTT） |
| 2 | v1 Cython skew 计算器（inventory_skew_calculator.pyx） | 已被 v2 线性带形取代（现役=pmm_mister）；Cython 依赖对 Go 栈无意义；零和形语义与 O 目标（缩放阻尼）不同型 |
| 3 | PMM spread 阶梯层模型（buy_spreads/sell_spreads 不等距价差档） | O venue bot=均匀 gridNum 等距档，引擎内部不可见；层模型差异属执行面形态非可移植思想 |
| 4 | 零售默认参数作证据（target=0.5/min=0.3/max=0.7/min_skew=1.0/leverage=20/cooldown=60s 等） | 批次3 教训钉死：阈参数须自回测——HB 默认值只证「量级存在」不证「取值正确」；min_skew=1.0 默认关本身即反证（作者也不敢默认开） |
| 5 | Global TP/SL 两相位关仓机件（:392-535） | O 已有等价物：verdict.go 平判+killWatch 显式拔线+launchfund 歧态势 hold；两相位直读交易所仓的防延迟设计可作**思想参考**（O 快照 5min 粒度下仓位直读优于账推导）但码不搬 |
| 6 | keep_position/positions_held 持久化模型 | O 用 fin_position 族+fin_bot_equity_snap 快照账，持久化语义已覆盖；HB 的 executor→position 移交是框架内建需求非普适需求 |
| 7 | 「趋势市网格区间顺移」作为 HB 卖点引用 | **实证修正**：GridStrike 无内建顺移——静态区间+出界自闭+回界重建+边界 is_updatable 外部热更（grid_strike.py:30-32,79-105）；顺移=部署层职责。提案/文档引用须按此口径，禁把「顺移」记为 HB 引擎能力 |
| 8 | MultiGridStrike 多区间编排 | O 单 bot 单带宽粒度，需求不存在；config-hash 摘除机制思想可留档（O 判决环 state 迁移已等价） |

不搬清单 8 条。

## 6. 附：spec 表述实证修正登记

- spec 称「GridStrike V2（2025 现役，StrategyV2 框架）：逐层 executor——
  每层网格独立止盈/止损/时间限，层不永久套牢；**趋势市网格区间顺移
  而非原地挨打**」——前半实证成立（逐层状态机+TripleBarrier+
  POSITION_HOLD 移交，§1.3/1.5）；**「顺移」不成立为引擎内建能力**：
  代码实证=静态区间+出界三重障碍自闭（limit_price/time_limit/
  trailing_stop）+回界同区间重建（grid_strike.py:79-105 无任何区间
  重算逻辑）；区间参数 is_updatable=True 仅表示外部可热更，趋势
  跟踪须部署层自实现（quantum_grid_allocator.py 的 BB 动态网格是
  另一策略非 GridStrike 本体）。
- spec 称「inventory skew 实现位（v1 在 pure market making 系，v2 在
  PMM Controller+PositionsHeld——2025-04 v2.5.0 起）」——实证成立：
  v1=inventory_skew_calculator.pyx（Cython，零和形）；v2=
  pmm_mister.py `_update_position_state`+`create_actions_proposal`
  （缩放阻尼形），positions_held 聚合在 executor_orchestrator.py:234。

## 7. 交付物对照（spec 五件）

| spec 件 | 本文落点 |
|---------|---------|
| ①机制规格书 | §1.1-1.5（skew v1/v2 公式+GridExecutor 层状态机+TripleBarrier+PMM 生命周期+positions_held） |
| ②O 网格差异表 | §2（9 行，行号锚双侧注） |
| ③适配提案 | §3（决策层/参数层/执行层远期三档+regime 关系+参数化候选键） |
| ④可证伪 EV 公式 | §4（收益/成本两轴公式+λ 收敛模型+13 天实盘日表+反事实回放四步+预钉证伪线） |
| ⑤不搬清单 | §5（8 条含 spec 表述修正） |

禁线遵守：零码改零交易零配置变更（纯文档）；未出施工提案为落地
令（§3 标「设计草案」）；零售默认参数仅作机制存在性证据未引为
取值证据（§1.1/§5-4 双处明记）。
