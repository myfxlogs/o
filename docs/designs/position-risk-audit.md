# position-risk-audit —— 仓位风险审计原子契约（工单 O-54618 波次二 B4）

> 审计/可见性层 canonical——**零交易行为变更、零闸接、零 sizing 改动**。
> 目标：生产上每个风险敞口原子可复查——它有多少风险单位、最大可信
> 亏损多少、保证金/敞口构成是什么、缺什么输入。
> B4=可见性收尾件，不等于「组合级风险帽 active 拒开」（B3 仍 shadow）。

## 一、风险审计原子（atom）

五类来源——扫表驱动禁硬编码名单（cmd/core/riskaudit_book.go 装配）：

| kind | 源 | 身份/敞口口径 |
|---|---|---|
| `position` | `fin_position state<>'closed'` 联 `fin_strategy`(template_ref=fam/venue/direction) | 未闭合仓；gross=notional_usd；net=gross×direction 符号（single-leg perp 精确，多腿/无方向=NaN 不虚构） |
| `bot` | `fin_bot_order state='launched'`+最新 `fin_bot_equity_snap` | 网格占用资本=investment；方向不可测（库存偏置未测）→net=NaN+`direction_unmeasured`；快照超龄→`stale_source` |
| `cmc_pos` | `fin_cmc_positions` 每账户最新抓取批 | 按 account+instrument+direction 聚合为原子；gross=Σ|qty|×评估价中值；`margin_amount` 汇总=exact margin |
| `trx_*` | `fin_trx_account` 最新快照 | trx_liquid/trx_stake 两原子；质押部分 locked（unfreeze 期不可减）；风险单位 `not_applicable` |
| `holding_*` | `fin_holding` | 停泊/Earn/现货原子；`notional` 列=ccy 计价名义额（fin_0013 钦定——非 USD），stable ccy 才按 USD 本位入值（notional 优先 amount 兜底）；非 stable 无价折算→不入原子+`insufficient:holding:<kind>:<ccy>` 警告记名（fail-closed 显缺非虚构） |
| `external_enrolled` | `fin_external_position state IN ('open','stale')`（O-69300——venue_pos_beat 同源 positions 枚举登记的册外实仓） | venue 实读快照：gross=notionalUsd；net=±gross（SWAP/FUTURES 单腿精确，余型=NaN）；margin=imr 实读 exact/杠杆 proxy/1x 名义保守；stale→`stale_source`；无 fam→帽上下文不适用如实缺 |

**矿存敞口区**（O-69300 件③——`GetRiskAuditResponse.mining_exposure`，
非原子行）：挖矿库存=off-book 外生多头输入，`mining.*` config 键面
（est_btc/daily_yield_btc/owner_share）由裁定/业主面维护非系统自估
（owner 写域——DM 自主径物理不可达）。净敞口=库存多−对冲空−
系统内净多（对冲空=external_enrolled∧inst=hedge.inst_id∧net<0
原子和；系统内净多=交易面 atoms net 可测和剔对冲腿防双减、trx/
holding 停泊剔出）。quality_flags 恒带 `exogenous_input`——
外生输入登记值防误当实测；`est_ledger_diverge`=估计与
mined_inventory 账末值偏差>0.005BTC（裁定面校准提示）；
`mining_config_missing`=est_btc 键未登记。

## 二、字段契约

机读字段（proto `RiskAuditAtom`——**所有 double 走 optional/has 位，
禁 0 冒充未知**；不可测=字段缺席不是 0）：

- 身份：`atom_key/kind/ref_id/fam/venue/inst/coin/direction/state`
- 敞口：`gross_usd/net_usd/locked_usd/cluster/stale/asof`
- 保证金：`margin_usd + margin_quality`（词表见§四）
- 风险单位：`unit_notional_usd/unit_n/r_unit_usd/max_loss_usd/implied_f`
- 帽对照：`f_active/n_cap/cap_state/cap_utilization`（fam 级上下文——
  n_cap=族帽值非本原子值）
- 质量标：`quality_flags` 机读 csv

## 三、计算纪律（单源——禁平行口径）

- `r_unit/unit_notional` 解析=`riskcap.ResolveRUnit`（B1/B2 单源：
  ①`riskunit.fam.<tmpl>.r_unit_usd` ②dir 单腿族=unit_notional×
  (stop+fric) ③`riskunit.inst.<inst>.*`）——**dir 持仓审计传运行时
  stop/fric**（`lifecycle.dir.stop_frac` 缺省 `legset.DirStopDefFrac`、
  `lifecycle.friction_rt` 缺省 `legset.DirFricRtDefFrac`，与 shadow/
  sizing 同径覆写）——修掉「审计因 0 入参必然 no_runit」假缺口。
- `unit_n=gross/unit_notional`（uNot>0 才计；缺=`no_unit_notional`）；
  `max_loss=unit_n×r_unit`；`implied_f=max_loss/NAV`（Vince f=nR/E
  反读——`riskunit.FImplicit` 同构；NAV 缺=字段缺席+`nav_missing_or_stale`）。
- **DCD/premium 有界族**（`excell.LegShapeOf(fam)==ShapeDCD`）：
  `UnitIsR`——单位名义=R_unit 自身（B1 premium 口径，premium≤ 计数）；
  无法证 premium 时照常标质量不猜。
- **网格 bot**：unit_notional=`last_details.singleAmt×可参考价`
  （md_klines 1D 确认收盘同 venue/inst 优先）；不可得=`investment/
  gridNum` 估算+`unit_estimated`。`r_unit` 按族种子等比缩放
  （`r_unit_eff=r_unit_seed×(层名义/unit_notional_seed)`——全穿损失
  带宽同比例放大，标 `grid_upper_bound`）；禁把通用 $10 当层名义不标。
- **CMC**：`margin_amount`=exact margin 必显（`margin_exact`）；
  无 fam/r_unit → `no_runit` 显式标。
- **OKX perp margin**：无可靠持久化/现读来源→conservative proxy=
  1x 名义上限+`margin_proxy`；不冒充 exact；确无合理估计=`margin_missing`。
- **TRX 质押/Earn/停泊/稳定币**：参与敞口构成，风险单位
  `not_applicable`（exempt——不硬造 R_unit）。
- **NAV**：canonical `md_equity_curve ccy='NAV'` 48h 内最新帧；
  含 tron 链上本金原子时 summary 必出 `nav_scope` 覆盖警告
  （分母缺口如实示警——本票不修 NAV 分母语义）。

## 四、质量词表（机读——缺=显式标，禁 0 冒充）

`ok` / `no_runit`（R_unit 不可解）/ `no_unit_notional`（单位名义缺
→按 1R 保守计并标注）/ `no_f_active`（族帽键缺——帽上下文不可知）/
`nav_missing_or_stale` / `margin_exact` / `margin_proxy` /
`margin_missing` / `margin_not_applicable` / `direction_unmeasured` /
`unit_estimated` / `grid_upper_bound` / `stale_source` /
`not_applicable` / `insufficient_input`

`margin_*`/`not_applicable`/`grid_upper_bound`/`stale_source`=信息级
质量标（非缺输入）；`no_*`/`unit_estimated`/`direction_unmeasured`/
`insufficient_input`=缺输入标（summary.missing_inputs 计数位）。

## 五、响应三段（`GetRiskAudit`）

1. `summary`：NAV（optional）+nav_ok+nav_warnings+原子数+
   缺输入计数+组合保证金 U（Σused/Σequity——B3 `portcap`
   MarginAcct 同源读面）+超帽/近帽计数。
2. `rows`：逐原子（§二字段契约）。
3. `families`：逐 fam 聚合——`unit_n_total/max_loss_total/
   implied_f_total/f_active/n_cap/cap_utilization/cap_state/
   missing_count`。帽=族级约束：`n_cap=floor(NAV×f_active/r_unit_fam)`
   （Vince 3.34——`riskunit.Units` 单源），`cap_utilization=
   unit_n_total/n_cap`。**totals=已测原子部分和**（partial sum——
   不可测原子只计入 missing_count 不进和；全原子不可测→totals
   optional 缺席非假 0）。`cap_state`：`no_cap`(f 键缺∨帽上下文不可达)/
   `under_cap`/`near_cap`(util≥`riskaudit.near_cap_util` 缺省 0.8)/
   `over_cap`(util≥1)/`partial_cap`——**欠判纪律**：over/near 是告警
   侧对已测和如实断言（缺输入不降级）；under 只覆盖已测原子，
   `missing_count>0` 时降级 `partial_cap`（部分可测欠判——不给
   「帽内」安全错觉；零已测+零缺输入=真空仓帽内如实）。
   原子级帽对照只分 under/over（near=聚合带宽语义，fam 行为权威判态）。
4. `mining_exposure`（O-69300）：矿存敞口区——外生输入登记
   （§一尾注），非原子行不入 rows/families；键缺/区不适用=消息
   缺席。量表帧 `mining={...}` 段同源携带（指纹含区量化值——
   敞口真变必翻帧）。

## 六、账行与读面分工

- **API/面板**：请求时现算当前读面（ops_event 帧非 UI 数据源）。
- **量表帧**：`metricBeats` 群尾挂——`ticket='position_risk_audit'`、
  `event='量表'`、`seat='探测席'`，单帧机读
  `v=<fp> atoms=N missing=K nav=… navok=… margin_u=… over=… near=…
  warns=<csv> fam[<fam>]={atoms un cap util <cap_state> miss}
  <atom_key>={k fam venue inst dir g un r ml f q}`；
  `gaugeDue` 同纹抑闸，指纹只含结构/质量/风险输入与 quantized 风险
  结果（USD 整元、比率千分位——价格噪声不入纹，NaN→哨兵位）。
- **拍距**：`riskaudit.beat_minutes`（fin_0321 种子 30min）；
  `riskaudit.near_cap_util`（种子 0.8）——dm 域册登在案。

## 七、禁线（spec 钦定）

零交易/零平仓/零开仓/零 sizing/零闸行为变更；禁改 B1/B2/B3
canonical 语义（缺陷如实标或另立票）；禁硬编码 venue/币种/族名单
（扫表+config taxonomy）；禁 UPSERT 快照表（append-only+现算）；
禁把 missing/proxy/stale 显示成 exact 或 0；禁动业主红线/既有敞口
上限/f_active 种子值。
