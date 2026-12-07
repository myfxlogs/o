# 证据→规模阶梯 canonical（O-54608 · 波次二 C1）

> 「证据变硬才加仓，证据变坏自动降级」的机器可执行语言。
> 本文件=canonical 唯一真源；执行面=`internal/portfolio/evladder`（纯函数）
> +`cmd/core/evladder_*.go`（shadow 量表拍，零闸接）。
> 方法锚：`skills/策略评估与仓位` 统计判据面（B.12/1.01/C.01-C.06）+Vince。

## 0. 硬边界（先于一切定义）

1. **输出=证据字段+规模建议**——阶梯不产生任何下单/停用/摘牌动作。
   统计判据**禁当自动扳机**（skill 硬停止）；kill/disable 归现有裁定链。
2. **「1 单位未定义不套公式」**——仓位规模公式 n=f×E/R_unit 的消费约
   定见 §4；R_unit 由 B1 canonical（`docs/designs/riskunit-canonical.md`，
   分支 feat/54602-riskunit-shadow）定义，本阶梯不重造。
3. **全阈值=config 键**（`evidence.ladder.*`，app_config 可热调）——
   代码内零判据字面量；§2 表列的「canonical 初值」=缺省回退值非外部
   默认参数引用（批次3/4 教训：外部零售默认不作取值证据）。
4. **证据非判据**——量表行是观测面；任何消费面（B2 接入/D 分配）
   引用本阶梯输出时须自带裁定链，阶梯自身不升级任何权限。

## 1. 证据主体与枚举（机读）

主体键语法（扫表驱动，禁硬编码名单——新族部署即入闸零码改）：

| 前缀 | 来源表 | 实然档 act |
|---|---|---|
| `strat:<template_ref>` | fin_strategy state∈{live,probe,paper}（排 simdrill%） | max(state)：live→live_small, probe→probe, paper→paper |
| `bot:<venue>:<inst_id>` | fin_bot_order state='launched' 按 venue+inst 聚合 | live_small |
| `earn:<venue>:<product>` | fin_holding kind='earn_flexible' 按 venue+product 聚合 | live_small |

注：strat 族的 paper/probe/live 为同族不同档成员——族级证据聚合，
act 取最高在册档。retired 族不入枚举（dormant=阶梯外，证据史保留）。

## 2. 四维证据机读定义

每维产出字段集（全部可 NaN——无样本如实缺不填 0）：

### 2.1 统计维 `stat`

| 字段 | 口径 | 来源 |
|---|---|---|
| n_closed | 窗内已平仓笔数 | strat=fin_position 90d；bot=观测日数；earn=利息日数 |
| entry_days | 入场日聚类数（依赖性检验单元） | strat=R 聚类入场日；bot/earn=日序列长 |
| wins / wilson_lb | 胜数 / B.12 下界 L=P−Z·((P(1−P))/(N−1))^.5，Z=1.645 单侧 | evstat.BinomLB |
| mean_r / t_stat | 聚类均值 / 聚类 t（**依赖性检验=按日聚类**，强于游程 Z 对本数据形——日内多笔相关已被聚类吸收；N<30 降级标注由消费面负责） | evstat.ClusterStat |
| need_n | NeedN 反解最小样本 | evstat.NeedN |
| paper_days / paper_net_usd | 纸面有效日数 / 纸面净额（成本后含 fee/funding/swap） | famedge 纸簿段复用 |

**盈亏不对称纪律**（skill 硬停止）：wilson_lb 只度胜率二元，**不替代
pnl 判据**——L4 双门槛（wilson_lb∧t_stat）外，成本维 net_expect 符号
独立把关；胜率高而期望负=成本维降级路径照常触发。

### 2.2 窗覆盖维 `window`

| 字段 | 口径 |
|---|---|
| active_days | 窗内有证据活跃日数（strat=fill/开平仓日并集；bot=快照日；earn=利息日） |
| regime_mask | 活跃日横跨的市场 regime 位掩码（bit0=up bit1=sideways bit2=down） |

regime 日标签=md_klines 宇宙（okx *-SWAP 1D confirm）14d 动量中位横切：
mom(d)=ln(c_d/c_{d−14})，中位>regime_up_mom→up、<regime_dn_mom→down、
余 sideways（宇宙/公式同 regime_beat——环境判断与方向信号同一世界切片）。
**覆盖=族活跃日∩regime 标签集**——单窗证据效力有限（54605 教训：
上行窗复算义务已成先例），多 regime 覆盖是 L3 门槛。

### 2.3 时间维 `time`

| 字段 | 口径 |
|---|---|
| survival_days | 族龄=全史首个底层实体创建→今日（日历天；strat=min created_at 含 retired——族生于首仓；bot=min launched_at；earn=首条利息 occurred_at） |
| retire_events | 族内死亡事件计数（strat=to_state='retired' transition 数；bot=同 venue+inst 非 launched 计数；earn=0）——**臂死过的族证据打折原料** |
| window_days / active_frac | 证据窗长 / 窗内活跃日占比（数据连续性） |

### 2.4 成本维 `cost`

| 字段 | 口径 |
|---|---|
| net_expect | **成本后**净期望（strat=真簿 meanR 优先/纸簿日均收益回退；bot=日收益均值 venue total_pnl 已含费资费；earn=日均利息 USD） |
| net_pos | net_expect>0（有样本时）——成本后非毛收益（54599 普查口径先例） |
| cost_share | 成本占毛额比（当前 NaN——占比分解待 C2 接 B1 成本面） |

## 3. 等级划分 L0–L4（瀑布判定）

判定序=**先窗/时后统计**——薄窗厚统计仍封顶 L2，统计是最后一关。

| 级 | 名 | 充要条件（全过才入级） |
|---|---|---|
| L0 | 无证据 | 真簿样本（n_closed≥min_closed_n ∧ entry_days≥min_entry_days）与纸面样本（paper_days≥min_paper_days）皆不成立；或纸面净≤0 |
| L1 | paper 阳性 | 无真簿样本 ∧ paper_days≥min_paper_days ∧ paper_net_usd>0 |
| L2 | 单窗 probe | 真簿样本成立 ∧（regime 覆盖<min_regimes ∨ survival<min_survival_days ∨ active_frac<min_active_frac） |
| L3 | 多 regime probe | 真簿样本成立 ∧ 窗覆盖+时间维全过 ∧（wilson_lb<wilson_lb_req ∨ t_stat<tstat_req ∨ 样本 NaN） |
| L4 | 足额样本 | L3 条件 ∧ wilson_lb≥wilson_lb_req ∧ t_stat≥tstat_req |

诚实预期（spec③）：现役多数族=L0-L2——证据薄是现实非施工错。

## 4. 规模档映射规则

### 4.1 档位序数

`dormant(0) < paper(1) < probe(2) < live_small(3) < live_scaled(4)`
（cooling/retired 在阶梯外——归现有生命周期裁定链）。

### 4.2 等级→建议档

| 等级 | 基础建议 | 成本维修正 |
|---|---|---|
| L0 | dormant | — |
| L1 | paper | — |
| L2 | probe | net_expect≤0 ∧ 有真簿样本 → 封顶 cost_cap_tier |
| L3 | live_small | 同上 |
| L4 | live_scaled | 同上 |

成本维封顶=「证据变坏自动降级」的机器化——净期望转负时建议档不再
随统计维上行（net_expect=NaN 无样本不封——不武断）。

### 4.3 尺寸内部分（消费约定，非本阶梯计算）

档内美元尺寸**不由本阶梯算**——消费 B1 canonical
（`docs/designs/riskunit-canonical.md`，已落地）：
`n_units = f × E / R_unit`，f=Vince 分数（策略评估与仓位②），
E=权益，R_unit=B1 册定义「1 单位最大可信亏损」
（`riskunit.fam.<tmpl>.r_unit_usd` 配置键，解析序=族种子→dir 单腿
运行时算→inst 兜底）。B1 已落地——gold_donchian R_unit 种子在案
（$489.25/oz，seed_n1 样本薄标）；**Earn/停泊族 B1 豁免**
（R_unit≈0 本金即权益）——earn 主体的 sug 档语义=停泊额档非
风险单位数，金额面不适用 n 公式。R_unit 仍缺族=「1 单位未定义
不套公式」——建议档只给序数不给金额。

### 4.4 几何阈值 T(2.02) 衔接

档内升格（live_small→live_scaled 的**尺寸**步进，非档位本身）锚
权益拐点：`T = AAT/GAT · BiggestLoss/(−f)`（skill ②，原书 2.02）——
固定单位起步何时升到下一单位的权益阈值。阶梯侧语义：**升档建议
只在权益越过 T 序列拐点时生效**——T 阈值序列=T^k（k=档序），
权益未达拐点=档位建议滞留（防「证据够但本金薄」的伪升档）。
T 的 AAT/GAT/BiggestLoss 输入=B1 R_unit 面汇合后供给，本 canonical
只钉「拐点驱动非线性跳变」纪律。

### 4.5 不对称滞回（防抖动）

| 方向 | 规则 | 理由 |
|---|---|---|
| 升档 | 须连续 shadow 建议≥目标档且首末帧墙钟跨度≥`up_hold_hours`(=48h)（读本票 ops_event 史自持态；O-70500 墙钟裁定——帧频指纹闸驱动非定拍，拍数语义墙钟强度失真两数量级） | 证据持续满足才动——O-53413 滞回闸思想复用，防单日噪声升档 |
| 降档 | 单拍即从谏 | 保守向——证据变坏不等确认期 |
| 平级 | 直通 | — |

滞回输入=**原始建议 rsug**（判级直出）非滞回后 sug——证据持续性
按真值计，滞回只平滑发布面。

## 5. shadow 协议（ops_event 量表契约）

- 票：`event='量表' ticket='evidence_ladder'`，拍节 `beat_hours`(=20h)
  指纹闸（gaugeDue 同纹抑——证据变=纹变自报）。
- 行格式：`v=<fp> fam=<key> lvl=<0-4> act=<tier> rsug=<tier>
  sug=<tier> n=<closed>/<entry> w=<wins> wl=<lb> t=<t> mr=<meanR>
  nn=<needN> reg=<n>/3 ad=<activeDays> surv=<days> dead=<n>
  frac=<activeFrac> net=<expect> pd=<paperDays> pnet=<usd> | …`
- 滞回史：读末 12 行本票解析 `rsug`/`sug` 字段（机读契约见
  `evladder_note.go` 头注）。
- expect_esc 断供登记在案（evidence_ladder 30h 阈）。

## 6. gold_donchian 首例全链演示（2026-12-02 实测）

**族**：`gold_donchian`——O-54600 GOLD# Donchian60/20 CFD paper 探针
（research.goldtr.* 判据键+fin_opp_template 注册，分支
feat/54600-gold-trend-probe 迁移重号 rebase 在途，**未落地**）。

**当前证据等级判词**：**L0/dormant**——生产三表实测零行
（fin_opp_template 无注册、fin_opp_eval 14d 零卡、fin_strategy 零仓）；
枚举面亦未现（无 live/probe/paper 策略、无 bot、无 earn 持仓）——
阶梯对它的正确读数=「还没出生」，非「证据差」。

**下一档门槛缺口清单**（每条=可执行证据件，非「继续观察」）：

| 目标级 | 缺口 | 量化门槛（config 键） | 依赖件 |
|---|---|---|---|
| L0→L1 | 部署落地+paper 积累 | paper_days≥10 且 paper_net_usd>0 | 分支 rebase 落地→eval 臂产卡→paper 策略开户≥10 有效日 |
| L1→L2 | 真簿样本 | n_closed≥10 ∧ entry_days≥5 | probe 阶段平仓笔数（GOLD# 单仓 hold_days=30 → ≥10 笔需 ≥~300 仓日/并发） |
| L2→L3 | 窗覆盖+时间 | regime≥2/3 ∧ survival≥60d ∧ frac≥0.3 | GOLD 与 crypto 宇宙 regime 相关性弱——须如实覆盖自身活跃日 regime（ CFD 价源 md_klines venue='mt5' 补盲在案 O-54601） |
| L3→L4 | 统计显著 | wilson_lb≥0.5 ∧ t_stat≥1.645 | 样本量 NeedN 反解（eval 卡 net_apr/gross_apr 史可预审） |
| 档→金额 | R_unit 已有 B1 种子 | n=fE/R_unit 可算：R_unit=$489.25/oz（B1 种子 seed_n1 标——样本薄随 evidence 续积换签）；f 待 Vince 分数输入 | B1 已落地——金额面只欠 f 与权益 E |

**首算消费证明**：阶梯从出生就有真实消费者——gold_donchian 每次
eval 臂产出都会推进 paper_days/net_expect，shadow 量表行自动携其
lvl/sug 字段；缺口清单即「距下档还差几件证据」的机读差距。

## 7. 消费面纪律（B2/D 线衔接约定）

- 本阶梯输出=**建议**——active 执行面已落地=`docs/designs/ladder-exec.md`
  （O-70510 C2：ladder_exec 拍七档状态机+cap 三线只压不抬+shadow
  对照自翻闸；档源仍本文件 sug/lvl 唯一真源零重算）。B2/D 线其余
  自动化消费仍须另走裁定链。
- 阈值调整=`evidence.ladder.*` app_config 键 dm 域（config-write-domain
  .tsv 在册）——改判据=改配置非改码，留 ops_event 参数调整行。
- 与 riskunit_shadow（B1）并行不互替：本阶梯答「证据够不够格升档」，
  B1 答「够格时多少单位」——D 线汇合点=档位序数×R_unit→n_units；
  C2 cap 三线之 risk 线即 B1 帽反解 USD 的消费实例。
- 验收审计面=`docs/designs/evidence-ladder-acceptance.md`（O-60490——
  已发帧判据复算对拍量表 evl_accept；本文件判据消费归其回环验证；
  其 §4 active 前提判据由 ladder_exec 自翻闸机器消费——见
  ladder-exec.md §4）。
