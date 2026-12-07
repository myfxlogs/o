---
schema_version: 2
id: paperlive-pipeline-starvation-not-breakage
kind: pitfall
risk: high
status: verified
keywords: [lifecycle, paper, probe, live, promotion, fin_paper_fill, grid_spot, fasttrack, xvenue_open, binance_dci, intake-mix]
scope: [internal/portfolio/lifecycle, internal/research/dcd, internal/platform/config]
summary: O-70360 取证定案——paper→live 零晋级非机制断裂=候选供给枯竭；三缺口点名（grid_spot 无记账臂/probe 态零证据通道/上游 intake 构成塌缩），xvenue_open=false 系业主钦定闸有效
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: doc
    ref: internal/portfolio/lifecycle/paper.go
  - type: doc
    ref: internal/portfolio/lifecycle/dirpaper.go
  - type: doc
    ref: internal/research/dcd/eval_persist.go
  - type: doc
    ref: internal/platform/config/binance_dci.go
  - type: ops_event
    ref: "O-70360 立案#78019后 2026-12-07；fin_strategy/fin_paper_fill/fin_opp_eval/fin_proposal 全账实读"
---

# paper→live 晋级链「零晋级」取证定案——断流≠断链（O-70360）

## 结论先行

144 paper / 2 probe / 3331 retired / 7d 零晋级的真相：**晋级机制本身无恙**
（历史 probe→live 1190 次迁移在案，Transition/闸序列逐行核证完好），
断流根因=**可晋级候选供给枯竭**——在册 paper 人口 ~93% 按设计不可晋
（dir 族对照簿/测量装置）或结构性缺证据通道（grid_spot 无记账臂），
历史可晋族的提案源同期枯竭或改道业主闸。

## 四取证谱（生产实账 2026-12-07）

### ① paper PnL 分布全谱（140 在册）

| 族 | 数 | 净额特征 | 晋级资格 |
|---|---|---|---|
| dir_perp_mom+mt5_dir_mom | 113 | 对照簿 MTM 摊提 | **O-52777 设计=paper_control_only 永不晋**（onsetEntryTmpl∩fasttrackTmpl→promote() 首闸跳过） |
| grid_spot | 26 | **恒=-一次性 fee（-0.016 档）** | 结构性死——无记账臂，永不达 net≥0.01 |
| perp-trend-daily | 2 | +8.45/负 | 近失：entryCondition 被「信号弱化 verdict=rejected」延评（设计内自解径） |
| funding-hedge | 2 | +0.04/0.005 | 近失：confGate 样本不足/LB≤0+funding 逆号延评 |
| stake-carry | 1 | +0.048 | 近失：income 笔数 4<5（funding 结算攒样本中，自解径） |

### ② 撮合失真审计

- **dir 族 MTM**（dirpaper.go）：`pnl=notional×(px/lastPx-1)`，价源
  `legset.MarkPx` 中价∪mark_index union——**零买卖价差/滑点/逐笔费**
  建模，仅开户一次性 fee（往返率/2）。证据系统性偏乐观：live 实付
  spread+slippage+双边费，paper 只付入场半费。代币化股票 CFD
  （XTSLA 类）价差大时失真显著。
- **carry 族**（paper.go/stakecarry/basis/xvenuepair）：funding 收入=
  真实 md_funding rate×notional——费率面真实，但对冲腿价差风险
  （basis 收敛/现货腿 MTM）不入账=净额只证租金流不证全策略。
- **grid_spot**：**零 PnL 仿真**——无任何记账臂消费其价格路径，
  26 只策略 fills 全谱=1 条 fee。execfam manifest 自标
  「live可达（闸未翻=待命非paper_only）」+ShapeGridBot 演习产能在案
  →**设计意图可晋级但记账面缺位=真断链#1**。

### ③ retired 3335 死亡解剖

- funding-hedge **1824**（55%）：paper_ttl_expired 主导——7d 沙箱
  TTL→退役→同键重铸循环；提案产出速度>证据积累速度的 churn 机，
  均龄 ~41d（entered_at 均值）后长眠退役。
- dir_perp_mom 529+mt5_dir_mom 165：dir 出场四路（止损/止盈/TTL/
  信号翻面）+TTL 机械退役——对照簿正常生灭。
- simdrill:cell:* ~200：演习产物格退役非策略尸体。
- 死亡环判读：**非病灶**——闸在按设计拒弱候选；但 funding-hedge
  高 churn 暴露「mint 速率 vs 证据窗」结构性错配（7d TTL 内
  funding 结算笔数攒不够 confMinFills=5+LB>0 的常见情形）。

### ④ xvenue_open=false 来历考古

- fin_0142_xvenue_exec.sql 播种默认 false=「灰度铁律」待 venue
  语义彩排+dmconfig 翻闸；cmd/core/xvenue.go fail-closed。
- ops_event 2026-11-08 裁决在案：「xvenue_carry=执行径未通评估无源
  =预期态非断供（exec.xvenue_open=false钦定闸——开闸后仍零才是
  病灶）」——**业主钦定闸有效**，开闸=业主 confirm 件本票不含。\n
## 断链点名（按贡献排序）

1. **上游 intake 构成塌缩**（主因）：11-15 后新策略 ~93%=
   dir 族对照簿/测量装置+grid_spot；历史可晋族断供——
   basis/quarter_basis 末提案 11-14；dcd_call/dcd_put 走
   Binance DCI exec-direct 旁路（**不经 lifecycle 管道**，
   persistEval eval_persist.go:79-84）；dcd_put 576 张 proposed
   eval 标 `binance_exec_template_off`=业主授权范围外
   （research.binance_dci.exec_templates 缺省["dcd_call"]，
   #51029 只裁 BTC-C）**按设计不消费非故障**。
2. **grid_spot 记账臂缺位**（真代码缺口）：live 可达族零 PnL
   仿真→26 只结构性永不到 minNet。
3. **probe 态证据通道缺位**（真代码缺口）：全部记账臂只扫
   state='paper'；fasttrack probe（O-41014 实盘小仓证明窗）真实
   PnL 落 fin_position.settled_amount/MTM 但 fin_paper_fill 恒空
   →confGate n=0<5∧net=0<0.01 结构性不可毕业。注：现存 2 probe
   =dir_perp_mom fasttrack 测量装置（fasttrack.go 自述「probe
   P&L 归举一反三裁族生死，本件不主张 edge」），毕业非其设计
   终局——缺口真实但当前无受害者。

## 戒律

- 「零晋级」类断言先分解人口构成再判机制——对照簿/测量装置/
  paper_only 族混入 paper 计数会制造「管道死了」的假象；
  fin_strategy.state 分布+template×state 交叉是第一诊断面。
- 评估卡 verdict='proposed' ≠ 提案在产——proposal_path 三态
  （binance_exec_direct/template_off/condition_gap_owner_domain/
  template_disabled）是「proposed 而无提案」的自释面，查
  fin_proposal 前先查 evidence.proposal_path。
- promote() 五闸（时长/净额/回撤+inst构型+confLB+entryCondition）
  全部 fail-closed 延评语义——「拦」多为自解径非否决，判死前
  先分清 defer（条件复满自解）与结构死（永不达判据）。
