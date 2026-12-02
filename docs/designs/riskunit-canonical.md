# 风险单位 canonical 设计（工单O-54602 B1——度量层先行，零钱径行为变更）

> 公式锚 = Ralph Vince《Mathematics of Money Management》(1992)——
> 公式编号=原书编号；源文本归档
> `/opt/o-research/artifacts/MathematicsMoneyManagement_1992_en.txt`（full-text
> 提取自 dl.fxf1.com PDF 镜像；工作副本 /tmp/vince.txt）。
> 本层职责=**度量**：1 单位/R_unit 口径统一 + shadow 并行记账 + Vince 公式换算。
> 不定义 f 值、不改任何仓位决策——判据归 `skills/策略评估与仓位` + 上游裁定。

## 一、「1 单位」族口径钦定

| 族形 | 1 单位定义 | 实例 |
|---|---|---|
| 方向单腿族（ShapeOKXSingleLeg/ShapeCFDSingleLeg） | 最小腿名义——OKX perp 1 张≈$10；CFD 0.01 手名义随品种 | dir_perp_mom/perp-trend-daily/mt5_dir_mom/gold_donchian（GOLD# 0.01 手=1oz≈$3600） |
| 网格族（ShapeGridBot/bounded） | 单层 line_notional | grid_spot/grid_cfd |
| 资金费/basis/跨 venue 双腿族 | 单腿最小名义 | funding-hedge/quarter_basis_*/xvenue-carry |
| DCD 族 | 1 合约 | dcd_call/dcd_put/vol_sell_* |
| Earn/停泊族 | **豁免**——本金即权益，R_unit≈0 无风险单位语义 | stake-carry/stable-park-usdg/earn_* |

## 二、R_unit 口径（1 单位最大可信亏损——禁理论止损距离）

**钦定口径=回测最坏单笔 ∨ 结构出场最坏+滑点，两源孰保守取孰；无可信源=键缺→
shadow 记 `no_runit` 不虚造（fail-closed）。**

| 族形 | R_unit 口径 | 解析径 |
|---|---|---|
| dir 单腿 | unit_notional×(dir.stop_frac+friction_rt)——结构出场最坏（dirpaper `cum<=-stop×notional`）+往返滑点 | 运行时解析（LegShape 注册表判形非字面量）；种子见 fin_0309 |
| gold_donchian | 回测实证最坏单笔 $489.25/oz（md_klines GOLD# 2026-02~12 203 棒 Donchian60/20，完成腿 n=1——**样本薄标 seed_n1，杆位随 evidence 续积换签**） | `riskunit.fam.gold_donchian.r_unit_usd` |
| 网格 | 全穿浮亏/层=line_notional×带穿越幅（±20% 种子——evidence 参数 runtime 精算=C 线扩） | `riskunit.fam.grid_spot.r_unit_usd` |
| funding/basis/xvenue | 翻转税+腿背离最坏≈名义 1~2%（种子） | `riskunit.fam.*.r_unit_usd` |
| DCD 买入 | premium 全额（max loss 有界钦定）；卖出=保证金口径另票 | `riskunit.fam.dcd_*.r_unit_usd` |

## 三、Vince 公式锚（对拍值=原书算例，测试件 `riskunit_test.go` 逐位复现）

| 编号 | 公式 | 本包函数 | 算例锚 |
|---|---|---|---|
| §1 | HPR=1+f×(−Trade/BL)；TWR=∏HPR；G=TWR^(1/n) | `HPR`/`TWR`/`GeometricMean`/`OptimalF` | 2:1 币 40 赌 f=.25→TWR=10.55，G=1.0607 |
| (2.02) | T=AAT/GAT×BL/−f | `ThresholdGeometric` | .50/.2428×(−1)/−.25=**8.24**；330.13/174.45×(−4899.57)/−.744=**12462.32** |
| (2.03) | T_conv=EQ+T−BL/−f | `ConvertedThreshold` | EQ=400,T=8.24→**404.24** |
| (3.34)(3.35) | K=E/Q；Q=W/−f | `Units`/`FDollar` | Q=6585.44；EQ=25000→K=3.796→3 单位 |
| (8.08) | U=Σf$/(Σmargin$×N) | `MarginCapU` | f$=[2500,2000,3000],margin=2000×3→U=**0.4167** |
| §8 权>1 | cap=min(U,1/maxW) | `PortfolioCap` | w=3→1/3=0.3333 摊薄上限 |

**单位数核心恒等式**：`n = f×E/R_unit`（(3.34) 等价形——Q=W/−f，W=R_unit）；
**隐含分数** `f_impl = n×R_unit/E` = shadow 读数主锚——实仓等效在跑什么 f。

## 四、shadow 旁路（零反馈回路）

- **落点**：`internal/portfolio/lifecycle/riskunit_shadow.go`——Runner 慢拍独立槽
  `riskunitShadowLoop`（paramIntakeLoop 同型，interval=`riskunit.shadow.interval_min` 缺省 60min）。
- **双扫描面**：①`fin_strategy` created_at 近窗（paper/probe/live 策略行=开仓决策事件）
  ②`fin_position` state='open' opened_at 近窗（真仓另记一行——execution→strategy 族映射）。
- **dedup**：ops_event note 首键 `sid=<id>:`/`pid=<id>:` LIKE 前缀判重——幂等不重行。
- **行形**：`seat=探测席 event=量表 ticket=riskunit_shadow note="sid=N: fam=.. inst=.. venue=.. notional=.. unit_n=.. r_unit=.. src=.. nav=.. implied_f=.. margin_use=.. n@f0.05=.. n@f0.10=.. n@f0.25=.."`——
  ref_f 网格=`riskunit.shadow.ref_f`（测度网格非钦定 f；f 值裁定归业主/策略评估面）。
- **R_unit 解析序**（resolveRUnit）：①`riskunit.fam.<tmpl>.r_unit_usd` 钦定种子
  →②dir 单腿形运行时算（unit_notional×(stop+fric)）→③`riskunit.inst.<inst>.r_unit_usd` 兜底
  →④三源皆空=r.rej `riskunit_shadow_no_runit` 跳过（行不写——无口径不虚造）。
- **NAV 读面**=`shapeGateNav` 同径（md_equity_curve ccy='NAV' 48h 鲜窗）；
  nav=0→行落 `implied_f=unset` 实报不虚构。

## 五、各族 sizing 现状普查（迁移前后对照输入）

| 决策点 | 现状 sizing 源 | shadow 后对照量 |
|---|---|---|
| paper 平 notional | `invest.paper.notional_usd`（lifecycle criteria 读） | implied_f vs ref_f 网格——平 notional 隐含 f 是否落在可守域 |
| fasttrack 小仓 | `probe.fasttrack_notional_usd` 直通 | 同上——小仓是否"过小即无信息"（T 阈对照） |
| okxgrid | evidence.capital→notional 兜底→`okxgrid.max_invest_usd` 帽；判加 `scale_size_usd` | 层数×层名义 vs n=fE/R_unit |
| DCD | notional→DcdQuote（notionalCcy 自 md_dcd_product） | premium=R_unit 有界族——n=premium 计数 |
| 总闸 | `risk.max_notional_usd` owner 域单仓名义帽 | 与 U(8.08) 组合上限互补：单仓帽+组合份额 |
| xvenuepair | notional 写 fin_strategy | 双腿背离 R_unit 口径 |

**迁移序**：B1（本票）=度量层落账→B2=判据对接（策略评估面消费 implied_f/ref_f 网格
定族级 f 裁）→C=组合层 U(8.08) 上限并入开仓闸（保证金约束+相关性输入另票）。
f 值钦定径不归本层——本层给读数，裁定归既有评估/业主红线机制。

## 六、验收取景

① 函数库=Vince 原书算例逐位复现（5 测试锚定 2.02/2.03/3.34-3.35/8.08/边界退化）
② 落账=部署后任一族新开仓事件 1 拍内 ops_event shadow 行现形（lookback 7d+dedup
幂等）③ 零钱径：无 fin_strategy/fin_position 写、无 sizing 判据改、无闸行为变——
旁路只读+ops_event 单表插。
