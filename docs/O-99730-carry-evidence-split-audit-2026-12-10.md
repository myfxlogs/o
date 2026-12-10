# O-99730 收租族证据分轨根修——实收口径族感知+原生币折算（2026-12-10）

规格：P1 cto_auto。源自 desk:81456/原 O-70590 方向。审计既有 spec
（O-70590-carry-fasttrack）与现状后补证据分轨，不得改变资金方向/
仓位/风险闸。验收须含生产证据和收益/息流口径说明。

裁定：**carryLiveGate 一刀切 `kind='funding_settle'`=收租族结构性
永毕不了业复发面实证成立**——DCD 息腿落 `interest` kind、价差族
收敛终值落 `trade_pnl`+现货对敲净额，旧闸对它们永远「样本不足」
fail-closed；且原生币实收腿（DCD settleCcy=标的本位 BTC/ETH 生产
实证在案）即便入册也会被币种混加污染。本票=族感知实收册+USD 折算
根修，钱径闸零放宽。

## 审计发现（修前病灶三层）

### F1 kind 一刀切=非资金费族永不可见

`carryLiveGate`（O-70590 落地版）样本=`fin_cashflow kind='funding_settle'`
归仓腿。生产实测收租族实收 kind 全谱（position_ref 归仓面）：

| 族 | 收租实收真实落账形 | 旧闸可见性 |
|---|---|---|
| funding-hedge | `funding_settle`（perp funding bills） | ✓ 可见 |
| dcd_call/dcd_put/vol_sell_* | `interest`（dcdlegs yieldSz 拆分息腿；本金腿 dcd_in/dcd_out=transfer 非租金） | ✗ 永不可见 |
| quarter_basis_long | 现货对敲净额（spot_buy/sell 本金腿对敲）+`trade_pnl`（FUTURES 腿实现盈亏） | ✗ 永不可见 |
| perp_quarter_spread | perp 腿 `funding_settle`+双腿 `trade_pnl` 收敛终值 | 部分（归仓缺口见 F3） |
| quarter-calendar-spread | 双 FUTURES 腿 `trade_pnl` | 部分（副腿归仓缺口） |
| stake-carry | perp 空腿 `funding_settle`（质押收益未入 cashflow 域=paper 参考簿记） | ✓ 口径内 |
| xvenue-carry/stable-park/staking-defi/sprd-atomic | — | 非 Drillable/骨架族不入闸面（语义登记） |

canon `carry-evidence-exam-mismatch` 适用边界节原文即预言此洞：
「carryLiveGate 现只收 funding_settle 结算流——DCD 权利金/价差收敛
族的执行成本实证口径待各族专属实收分量接入时扩展（现行为=样本
不足拦，fail-closed 不虚构覆盖）」。本票=该边界落地。

生产实证：`fin_cashflow` 归仓面 kind 分布——funding_settle 253 行
（234 有 position_ref，Σ=+2.017 USDT，几乎全部 funding-hedge 族）；
interest 834 行**零归仓**（833=earn 户停泊息 account 级
position_ref=NULL 设计内排除；1=BTC 0.00000491 DCD 结算息腿
2026-12-04 先于 O-71170 归因修复落账 position_ref=NULL 存量不回填）；
dcd_in/dcd_out 本金腿全 NULL（transfer 非租金正确排除）。

### F2 币种无折算=原生币实收结构性不可加

旧闸 `sum(amount)`/`feeSum` 全不分 ccy——若 interest/trade_pnl 腿
ccy=BTC（DCD settleCcy=标的本位实证：id=13423 BTC 息腿在案），
BTC 数量直接加进 USDT 口径 Σ=单位错配假账（O-34287 原生币各记
各域律的消费面违反）。修法=逐腿 `md_ticks <ccy>-USDT` 现价折 USD
（USDT/USD=1 直通），折不出=fail-closed 不虚构等值。

### F3 收敛族逐腿计数=本金污染（设计层二次根修）

价差族收入不落单一 kind：quarter_basis_long=现货多+期货空，收敛
租金=现货对敲盈亏（spot_buy -X/spot_sell +Y 本金腿净额）+期货
trade_pnl——两腿同仓（fin_position 每 execution 一行，linkLegCash
按 execution_id 补挂 position_ref 不受 inst 键限）。若把
spot_buy/spot_sell 当逐腿样本：买腿恒负=本金非租金，posFrac 被
结构性压向 ≤0.5=永阻。修法=**Pos 仓级净额径**：仅 state='closed'
仓产样本，仓内 Σ(Pos kinds)=收敛租金全谱（本金腿对敲自抵）。
持仓中仓不产样本——本金未对敲=未实现不冒充实收，收敛租金不虚构
加速（季度仓慢如实）。

## 修法（族感知实收册+USD 折算，闸语义不放宽）

- `execfam.CarryIncomeSpecOf(template)` 单源册：Legs=逐腿实收 kind
  集（funding_settle 周期流/interest 结算息——持仓中也产样本）；
  Pos=平仓仓净额 kind 集（spot_buy/sell+trade_pnl 收敛终值）。
  13 个 carry 模板全登记；册缺=fail-closed「实收口径未登记」。
- `carryLiveGate(ctx, sid, tmpl, notional)` 改签（paper.go 唯一
  调用点）：样本=Legs 腿级+Pos 仓级净额合并序列，minLiveSettles/
  minPosFrac/Σ>0/|fee|/notional 四判据原样；fee 腿同走 USD 折算。
- `carryUSDRate`：USDT/USD=1；原生币=md_ticks `<ccy>-USDT` 最新
  last（venue<>'sim'，dcd_paper 价源同径）；价缺/非正=fail-closed。
  折算口径=当下现价近似——判据=符号/量级/费率界足用，精确市值归
  对账面不虚构（注释钉明）。
- 分轨选择性实证保留：funding-hedge 生产腿面 spot_buy/sell 净额
  −24.2+trade_pnl −1.05（对冲方向噪声）若误入收入集必误判——
  族册隔离恰是防此（funding-hedge 只收 funding_settle=净租金）。

## 已知归仓欠账（如实注不虚构覆盖——fail-closed 方向欠账非放行）

- perp_quarter_spread 的 perp 腿 bill（funding_settle/trade_pnl/fee）
  inst 键≠仓键（仓键=期货键）→ingest.post 归仓查不到
  position_ref=NULL 不入闸面（O-71170 同型待修——证据欠账=该腿
  实收不可见，闸面只见期货腿半幅=方向噪声，结构性偏阻不偏放）。
- quarter-calendar-spread 副腿同缺口；sprd-atomic-basis 骨架族
  非 Drillable 不入闸面（语义登记）。
- DCD 息不可拆分时全额落 dcd_in 本金腿（dcdSettleWrite 机械）——
  息证据欠账=样本偏少不虚构覆盖；存量 NULL 腿 append-only 不回填。
- xvenue-carry mt5 CFD swap 端无 fin_cashflow 径=语义登记非全量。
- earn 停泊息（stable-park/staking-defi）account 级
  position_ref=NULL 归仓链天然不收——非 Drillable 不入闸面。

## 收益/息流口径说明（spec 验收要求）

闸判据语义=「真仓执行成本实证」非方向准确性：

- **样本**：Legs 径=逐腿实收事件（资金费每结算周期一笔、DCD 每
  结算一息腿）；Pos 径=逐平仓仓净额（收敛终值族无周期流，样本按
  仓周期累积——基差/日历收敛=季度尺度慢如实）。
- **净捕获**：ΣUSD>0 且正占比≥0.5——收租命题「持续净收」在真仓
  续存；币种折算后跨币种可比（BTC 息腿×现价≈USD 量级判）。
- **执行成本**：|fee|USD/notional≤2%——venue 实收费用界；现货腿
  买卖价差不入 fee kind 属已知欠账面（注释钉明不虚构覆盖），
  DCD 族 venue 费账未入 fin_cashflow=费率界对该族结构性宽松如实注。
- **本金隔离**：spot_buy/sell、dcd_in/dcd_out、acct_transfer 等
  本金/划转 kind 永不入收入集——本金不是租金（F3 污染根修）。

## 生产证据锚

- funding-hedge #288755（live，OKB-USDT-SWAP 12-09 进）：归仓腿
  funding_settle 7 笔 +0.01315 USDT、fee 31 笔 −0.46、spot 对敲
  −24.19 净额、trade_pnl −1.05——旧闸口径对本族本就正确，新册
  口径不变（回归等价）。
- DCD #42（dcd_put BTC-USDT-261204-66000-P，closed 12-04，策略
  retired）：息腿 BTC 0.00000491 落账但 position_ref=NULL（先于
  O-71170）——新闸对存量腿仍不可见（append-only 不回填），对
  修复后新结算腿可见+BTC 折算=本票解锁面。
- dcd_call retired 244 策略=dead_signature paper_ttl_expired 提案
  死批（未开真仓）——非闸面病灶；vol_sell 族零仓。

## 测试

- `TestCarryLiveGateFamilyKinds` 六案：dcd_call USDT 息腿放行 /
  dcd_put BTC 息腿×md_ticks 折算放行+dcd_in 本金腿不入册 /
  跨族隔离（dcd_call 仅 funding_settle 腿=样本不足）/
  quarter_basis_long 四平仓仓净额放行+open 仓不产样本 /
  册缺模板 fail-closed / ETH 息腿无价=折算价缺 fail-closed。
- `TestEvidenceClassRegistry` 扩展：carry 轨全模板必登记实收口径
  （新族漏登分量册=锚先红反向保险）。
- 既有五案全绿零回归（funding-hedge 径行为等价——Legs={funding_
  settle} 与旧 kind 单值同义）。

check: `O_TEST_PG_DSN=… go test ./internal/portfolio/lifecycle/
-run 'TestCarry|TestEvidenceClass|TestOpenProbeCarry'`
result: 7/7 绿；lifecycle+execfam 全包 157 测绿零回归。
