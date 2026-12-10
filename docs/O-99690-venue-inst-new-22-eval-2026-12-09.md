# O-99690 venue_inst_new 22件研究评估轨——逐卡补齐三档裁定

> 2026-12-09 Dev 席交付。spec=「研究/评估票。禁止自动激活新资产类或
> 策略族。22件逐卡补：venue/资产类/流动性/深度/资金费或基差/可执行
> 容量/净收益公式，输出丢弃/观察/可提案三档。任何激活回COS/业主。」
>
> **证据链**：机筛净面 #97490（22件 vol≥$100k∧range≥1%∧live）→ 研究席
> 判读处置行 #97671（22帧全销 remaining=0，产出卡#642460/#642461
> proposed，送审行#97672→intake hou:97672=waiting_cos 待 COS 裁）→
> 本票=逐卡字段补齐件，**不改判读结论、不激活任何族**。

## 一、三档总览

| 档 | 件数 | 构成 |
|---|---|---|
| **可提案**（→COS/业主裁决，禁自动激活） | 4 | XAUT/PAXG→卡#642460 goldtoken-xau-basis；STETH/JITOSOL→卡#642461 lst-underlying-perp-carry |
| **观察**（既有评估器在跑，本拍判词阴性——机器继续扫不立新族卡） | 12 | grid 族 ACE/CFG/LAT/XCH/BRL1/WIN；funding/dir 族 BLEND/CT/JCT/ORDER/POL/WAL |
| **丢弃**（零覆盖+量额亚阈——非研究卡，覆盖落地可重筛） | 6 | CARDS/CSPR/FLUID/KAIA/PROMPT/ZBCN |

## 二、逐卡表（22件全量）

### 可提案档

| venue | 资产类 | 流动性 vol24h/range | 深度（代理） | 资金费/基差 | 可执行容量 | 净收益公式 | 处置 |
|---|---|---|---|---|---|---|---|
| okx:XAUT | goldtoken（XAU 代币化） | $8.13M / 1.6% | 1%日量≈$81k；klines 113根至12-08 | XAU-USDT-SWAP×现货基差：59根1D median premium **+35.61bp**（#97671实测） | ~$81k/1%日量档——中小仓位可行 | `basis_conv=(premium_bp−taker往返~10bp−滑点)/持有期`——卡#642460 proposed | **可提案→COS** |
| okx:PAXG | goldtoken | $1.34M / 1.6% | 1%日量≈$13k；klines 113根 | 同上基差 median **+28.61bp** | ~$13k/1%日量档——薄 | 同卡#642460（PAXG 腿容量弱于 XAUT） | **可提案→COS** |
| okx:STETH | lst（ETH 质押） | $1.31M / 4.2% | 1%日量≈$13k；klines 113根 | Lido 质押 APR≈**3.3%**；现货×ETH perp 基差面 | ~$13k/1%日量档——薄 | `carry=min(质押APR,基差年化)−费拖`——卡#642461 proposed | **可提案→COS** |
| okx:JITOSOL | lst（SOL 质押） | $104k / 3.9% | 1%日量≈$1k；klines 100根 | JitoSOL APY≈**5.7%** | ~$1k/1%日量档——**极薄，容量近零** | 同卡#642461（JITOSOL 腿容量为卡内最弱环） | **可提案→COS** |

### 观察档（既有评估器覆盖·本拍阴性）

| venue | 资产类 | 流动性 | 深度/覆盖 | 资金费/基差 | 容量 | 净收益公式（既有族引用） | 处置 |
|---|---|---|---|---|---|---|---|
| okx:ACE | crypto | $516k / 36.8% | klines 105根至12-06 | grid_spot 最新=**band_blown** | 1%日量≈$5k | grid_band_capture（既有 grid evaluator 在扫） | 观察 |
| okx:BLEND | crypto | $31.78M / 18.5% | klines 120根+BLEND-USDT-SWAP 腿在 | 7d funding APR **−16.79%**（#97671实测）；扫描=net薄 | 1%日量≈$318k | `funding_carry_net=funding_apr_7d−费拖−极端阈` | 观察 |
| okx:BRL1 | stable_lst | $152k / 1.8% | klines 99根至11-29（偏陈） | grid 最新=**net_thin** | 1%日量≈$1.5k | 同 grid 族 | 观察 |
| okx:CFG | crypto | $122k / 9.9% | klines 102根至11-28（偏陈） | grid 最新=**band_blown** | 1%日量≈$1.2k | 同 grid 族 | 观察 |
| okx:CT | crypto | $15.73M / 7.3% | klines 142根+CT-USDT-SWAP 腿在 | 7d funding APR **+11.57%**；成本/极端阈未过 | 1%日量≈$157k | 同 funding_carry_net | 观察 |
| okx:JCT | crypto | **$2.196B** / 14.1% | klines 24根（薄）+JCT-USDT-SWAP 腿在 | 7d funding APR **+17.19%**——全场最高量×最高费率，但阈未过 | 1%日量≈$21.96M——容量面最大 | 同 funding_carry_net | 观察（量×费双优先盯） |
| okx:LAT | crypto | $593k / 27.9% | klines 109根至12-06 | grid 最新=**band_blown** | 1%日量≈$5.9k | 同 grid 族 | 观察 |
| okx:ORDER | crypto | $9.75M / 5.0% | klines 120根+ORDER-USDT-SWAP 腿在 | 7d funding APR **+2.01%**；dir/trend=**no_breakout** | 1%日量≈$97.5k | 同 funding_carry_net | 观察 |
| okx:POL | crypto | $31.26M / 3.9% | klines 228根（最厚）+POL-USDT-SWAP 腿在 | md_funding 均值 **−4.70%/yr**（196行至12-07）；判词=**funding_not_extreme** | 1%日量≈$313k | 同 funding_carry_net | 观察 |
| okx:WAL | crypto | $42.87M / 6.4% | klines 120根+WAL-USDT-SWAP 腿在 | 7d funding APR **−2.05%**；扫描=net薄 | 1%日量≈$429k | 同 funding_carry_net | 观察 |
| okx:WIN | crypto | $938k / 24.4% | klines 100根至12-07 | grid 最新=**net_thin** | 1%日量≈$9.4k | 同 grid 族 | 观察 |
| okx:XCH | crypto | $114k / 9.7% | klines 100根至12-05 | grid 最新=**band_blown** | 1%日量≈$1.1k | 同 grid 族 | 观察 |

### 丢弃档（零覆盖+量额亚阈）

| venue | 资产类 | 流动性 | 深度/覆盖 | 资金费/基差 | 容量 | 处置理由 |
|---|---|---|---|---|---|---|
| okx:CARDS | crypto | $143k / 5.1% | **md_klines=1 占位行·零覆盖**；无 SWAP 腿 | 无 perp=无资金费面 | 无法假设——量额亚阈 | 丢弃（覆盖缺口记档） |
| okx:CSPR | crypto | $123k / 7.4% | 同上零覆盖 | 无 | 同上 | 丢弃 |
| okx:FLUID | crypto | $110k / 11.5% | 同上零覆盖 | 无 | 同上 | 丢弃 |
| okx:KAIA | crypto | $387k / 3.3% | 同上零覆盖 | 无 | 同上（丢弃组内量最大仍亚阈） | 丢弃 |
| okx:PROMPT | crypto | $133k / 13.3% | 同上零覆盖 | 无 | 同上 | 丢弃 |
| okx:ZBCN | crypto | $300k / 6.1% | 同上零覆盖 | 无 | 同上 | 丢弃 |

## 三、判读要点（承 #97671 结论，本票只补字段不改判）

1. **机筛「高波动+成交额」≠ alpha**：12 件观察档全部已有族评估器
   在跑（funding/grid/dir/trend 自动扫 md_funding/md_klines 全量
   inst），本拍阴性=阈未过非盲区——不立新族卡，机器继续扫。
2. **量×费错配**：JCT 量最大（$2.2B）费率最高（+17.19%/7d）仍判
   阈未过——成本/极端阈是瓶颈非信号缺失；POL 量大（$31M）但 funding
   均值为负（−4.70%/yr）=carry 方向天然不利。
3. **可提案两卡的容量短板**：XAUT 腿最强（$81k/1%日量），PAXG/STETH
   ~$13k、JITOSOL ~$1k——卡#642461 的 JITOSOL 腿容量近零，COS 裁时
   应按「卡可立、腿分级」读。
4. **丢弃六件**：零 md 覆盖+无 perp 腿+量额 $104k-$387k 亚阈——
   「无 depth 持久史下不可假设容量」是结构性判据非暂时缺数据；
   若日后采集覆盖落地可重筛，不必现在立项。

## 四、移交

- **激活面**：零——本票未触钱径/未改码/未提案激活；卡#642460/
  #642461 维持 proposed 态在 hou:97672=waiting_cos 队列，裁决权属
  COS/业主（spec⑥）。
- **数据缺口**（承 #97672 送审注）：gold/lst evaluator 实装+
  depth 持久采集+issuer hedge_ratio 机读面——非本票范围，留档。
- **重筛触发**：venue_inst_new 机筛下拍若再产净面，丢弃六件以
  「覆盖落地」为唯一重审条件。
