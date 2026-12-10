# O-99700 NAV 残差证据链取证（2026-12-09）

规格：P1 账务真相取证。严禁调账填平。四假设=CORE/VVV ledger 行、
fin_cashflow 未释、venue 快照、MT5 桥、NAV 时间对齐。
裁定：**口径缺陷成立——残差系 NAV 多峰采样伪影+未实现 MTM 无桶，
非账面错账；不调账。**

## 结论先行

`books_beat` 的「ΔNAV−flow−pnl=未释」残差升件（未释 −402→−441 持续，
尖峰 −1969/+1063）**不是钱丢了**，是 `ccy='NAV'` 序列本身多峰
（multimodal）：同一时刻账本腿集合因活读/帧竞态在 ±$1.5k~$4.4k
多个模式间跳变，beat 拿相距 ~20h 的两个单点采样作差，模式不一致
即产幻影 ΔNAV。账面各腿数量（USDT/BTC/SATS/OKB/USD）逐快照核对
均自洽，无缺口。

## 证据链

### E1 NAV 序列多峰（md_equity_curve venue='ledger' ccy='NAV'）

12-09 全日 28 个 `report_daily` 快照，NAV 在三个模式间跳变：

| 模式 | NAV 区间 | 代表时刻 |
|---|---|---|
| 高 | ~12340–12365 | 13:46/15:04/16:56/18:02/20:27 |
| 中低 | ~10805–10827 | 08:30/10:07/12:36 |
| 深低 | ~7894 | 05:01/05:18 |

12-08 同型（~12770 高 vs ~11060 低）。快照= o-core 每次重启后
report Runner 首 cycle（`internal/ledger/report/run.go` navSnapshot，
`INSERT ... src='report_daily'` 全仓唯一写点）——当日 DEPLOY/
pipewatch restart-stale 密集，重启频次=采样频次。

### E2 腿透视：低模式=特定腿集合缺席（非估值漂移）

同 ts 全腿 join（venue='ledger' 按币行）：

- **中低模式**（08:30 USDT=8733.0021 / 10:07=8733.0312 / 12:36=8733.0598）：
  USDT 恒比正常模式**恰好 −1500.0000**，且 OKB/SATS 行整体缺席。
  对照 `fin_recon_component`：`okx:trading` USDT venue_total=
  **1500.0000000088621**（10:13 行）——差额与交易户 USDT 余额
  分毫不差。⇒ **交易户整腿在低模式快照中缺席**。
- **深低模式**（05:01/05:18）：BTC=**−0.0710**（正常 +0.0215，
  差 −0.0925 BTC ≈ $4.4k@50.5k），NAV=7894（Δ≈−4400 吻合）。
  ⇒ **+0.0925 BTC 腿（funding/earn 侧）缺席，余 binance 归属腿
  −0.071 独存**。

### E3 病灶 A：account 帧频道竞态→交易腿静默清零

`cmd/core/money_card.go:133` 帧查询
`channel IN ('account','balance_and_position') ORDER BY ts DESC
LIMIT 1`——两频道 upsert 表（`internal/data/okxpriv/parse.go:134`
ON CONFLICT 覆写最新态）取 ts 最新行。生产实测载荷键：

- `account` 行 keys 含 **`details`**（per-ccy eq/eqUsd，money_card
  唯一消费形）✓
- `balance_and_position` 行 keys=`pTime,trades,balData,posData,
  eventType`——**无 `details` 键** ✗

b&p 行胜出时 `json.Unmarshal` 成功、`Details=nil`、循环空转、
**无 note 行** → navBy 不算 miss → NAV 照写但交易户腿=0。
静默缺腿正是 nav_gate 当年修的「读败假零」同族病灶的竞态变体。

### E4 病灶 B：BTC 腿集合 flap + binance 负归属

- `fin_partner_payable` binance/BTC：Σamount=**0.092546**（合伙人
  2/3 应计），binance 现货全额≈0.0215 → `binanceMoneyRows`
  owner=full−payable=**−0.0710**——应付>余额产幻影负归属
  （`money_card.go:269` 只对 payable<0 设下限，payable>full
  未设防）。
- 正常模式 BTC=+0.0215 = binance(−0.071) + funding/earn BTC
  **+0.0925**（dcd_settle 凭据已将 BTC 登入 okx:funding/earn 域）。
  深低模式该 +0.0925 腿缺席（fundingLive `/asset/balances` 或
  earnLive `SavingsBalance` 活读在 boot 瞬态返零/缺行被
  `v==0→continue` 静默跳过）→ BTC 独剩 −0.071 → NAV −$4.4k。
  子源精确定位（funding vs earn）需活读埋点，机制面已闭合。

### E5 残差账对拍：幻影模式差=升件主因

books_beat 窗口两端 NAV 取「最新≥20h 前帧」——模式随机配对：

| beat | 窗口端点 NAV（实测值） | ΔNAV | 未释 |
|---|---|---|---|
| 12-09 11:09 | 12-08 13:59:33=**12780.30 高**→10:07=**10813.01 低** | −1967.29 | **−1969.96** |
| 12-09 07:04 | 12-08 ~09:10=**11284.12 低**→06:27=12295.75 高 | +1011.63 | **+1063.22** |
| 12-09 03:59 起各拍 | 高→高 | −402~−496 | −405~−441 |

模式一致时残差收敛到 −$400 档（见 E6）；模式错配时 ±$1k~2k
巨噪。未载类明细（owner_in/tron 15.36×2、interest/okx 0.30×21、
recon_adjust 0.95 等）合计 <$50，不构成主因。

### E6 结构性噪声底：未实现 MTM 无桶 + 陈腿

- `fin_pnl_bucket` kind 全集=fee/funding_settle/spot_buy/
  spot_sell/trade_pnl——**全 realized/现金口径，零未实现 MTM**。
  NAV 含 BTC/OKB/SATS/杂币持仓市值+ DCD 标记+MT5 权益，
  其日内漂移必然落残差——持仓簿非币价稳定品时 $200 闹鬼阈
  **低于噪声底**，慢漂 −$400/日即此项+真费用磨损。
- MT5 桥：mt5Live 权益入 NavTotal（`money_card.go:223`），
  但 md_equity_curve **无 cfd 腿**（venue×ccy 全集仅
  ledger/*+okx/USDT）→ MT5 日内盈亏既不入 pnl 桶也不进腿差
  透镜，纯残差——票面「mt5无bill源其进出落残差桶」注记属实。
- 陈腿：`ledger/CORE` 末行 12-04、`ledger/VVV` 末行 11-17——
  residLens 窗差恒报 `-ledger/CORE,-ledger/VVV`，量级可忽略
  但每拍噪声指纹不消。

## 四假设逐项裁定

| 假设 | 裁定 |
|---|---|
| CORE/VVV ledger 行 | 实有但**非主因**——陈腿只产 legs 指纹噪声，量级≈0 |
| fin_cashflow 未释 | 未载类合计 <$50/窗，**非主因**（03:59 拍 recon_adjust −1350×2+dcd_out −1350+acct_transfer 900×48 为独立大额窗，另案） |
| venue 快照 | **主因**——E2/E3/E4 腿集合 flap→NAV 多峰→beat 采样伪影 |
| MT5 桥 | 实有结构性盲区（无 bill/无曲线腿），**噪声底贡献项**非主因 |
| NAV 时间对齐 | 时间戳本身不错位；缺陷在**取值多峰**——点采样对模式敏感 |

## 口径缺陷清单（移交修票，非本票动工面）

- **D1（主）**：money_card 帧源竞态——b&p 行无 `details` 被当
  合法空帧静默清零交易腿。修向：帧查询钉 `channel='account'`
  ∨ details 缺席落 note 行走 miss 径。
- **D2**：BTC 腿 flap——funding/earn BTC ~0.0925 活读瞬态缺席；
  附带 binance owner=full−payable 应付>余额未设防产负归属。
- **D3**：resid 口径无未实现 MTM 项+闹鬼阈 $200 低于持仓簿
  MTM 噪声底——需 MTM 项/稳健估计（中位窗）/阈值重定其一。
- **D4**：陈腿 CORE/VVV 停写或标死，消 legs 指纹恒噪。
- **D5（放大器）**：o-core 重启频次=采样频次——部署churn期
  NAV 采样密度反常升高，D1/D2 命中率同步升高。

## 处置

- **不调账**：各腿数量、对拍、现金流均自洽，无账实缺口；
  残差=度量伪影。升件 `对账/nav_residual` 应按「口径缺陷
  在案」定性，重复升件抑制待 D1–D3 修票落地。
- 修票建议拆分：D1+D2=money_card/nav_live 活读面（钱径闸）；
  D3=books_beat/residLens 口径面；D4=陈腿清理。
