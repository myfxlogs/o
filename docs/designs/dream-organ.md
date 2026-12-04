# 「做梦」器官 canonical 预设计（O-60760）

> 立项权=业主令 2026-11-13 五器官钦定；排期=业主令 2026-12-02
> 「现在就登记✓+近期预设计←本档+缝隙期施工」三层钦定。
> 性质=canonical 设计档（docs-only——零 schema/零码面改动，
> 施工归后续票）。参照种子=dream-organ-mindmem-ref.md
> （MindMem 借鉴三机制——§6 逐条裁定）。
> 做梦=记忆巩固的发生场景：醒时事实落 episodic 层（ops_event
> append-only 不动），睡时（闲拍）巩固成可修订解读层（状态卡），
> 醒再临=按需检索不灌全量。

## 0. 取证账（实证数字非泛指——先取证禁纸上设计）

### 0.1 现役记忆面全谱（产行量级/拍距/原料/消费）

| 层 | 件 | 产行量级（实查 ops_event） | 拍距/产源 | 消费点 |
|---|---|---|---|---|
| 自态账 | `self_state` | 6727 行/23d≈292 行·d⁻¹,均 288B | 6h 拍 `selfStateBeat` | runbook 冷启动 SQL 直读末帧 |
| 连续自我 | `self_narrative` | 1568 行/22d，均 710B | dispatch 唤起拍机械拼帧+日行叙事 | runbook 指令单行读（取向面非真相源） |
| 自观账 | `self_aware` | 3463 行/21d≈165·d⁻¹，均 269B | 6h 拍 `selfAwareBeat` | runbook 本体觉三问 |
| 自模账 | `self_model` | 2288 行，均 152B | 同拍自模翼 | dispatch 拼 narrative「我能」段 |
| 收口账 | `会话收口` | 14d=1346 行，均 **161B**/场 | 场终自写∨壳兜底 | 下棒「上轮」+statecard `last_closeout` |
| KB 案卷 | 经验库条目 | 工程 626 条·4.4MB/经济 8 条 | 人工+教训矿 verdicted→canon | `recall.sh` 按未决词面 TOP8 挂 prompt |
| 教训矿 | `fin_eng_lesson` | 5 pending/134 verdicted/12 canon | `mine.sh` 预唤起半产 | inferLoopBeat 分流→canon |
| 冷启注入 | runbook+recall+statecard | 首 user 消息 **p50=41.5KB**（近 20 场） | run.sh 拼 PROMPT CLI 单参 | 会话第一 turn 上下文 |

### 0.2 上下文税实证（业主 2026-12-02 抱怨锚——715 档 export 实测）

- 冷启动注入体量：首条 user 消息（=runbook 45.2KB 全文+KB 召回
  TOP8+机械状态卡）p50=**26.6KB**（前半档）→35.6KB（后半档）→
  **41.5KB**（末 20 场）≈10-12K tok/新会话——runbook 占绝对主量，
  且随 canonical 增厚单调上行（first→last half +36%）。
- 会话总量：cognition p50=**4.06M** prompt tok/场，max 19.5M；
  cache 占比 p50=91-93%——**主税不是冷启动注入（≈10K tok≈0.3%
  场总量），是续会话窗口逐 turn 重计费**（事故场 10.59M/126 步
  =84K tok·步⁻¹ 的窗口重灌）。
- 巩固原料上限：ops_event 非量表语义行 ~800-2100 行·d⁻¹
  ≈130-300KB·d⁻¹（≈40-80K tok）；量表行 3.66MB·d⁻¹ 是已固化
  遥测——巩固器不重读原文，export 全文（单场可达 4M tok）禁喂。

### 0.3 临终损耗实例（收口件信息损耗——实案三件）

- ①**壳兜底收口全损**：14d 内 46/1346（3.4%）收口行=
  「unit 亡前会话未自写收口行」——整场认知态零自写账，只余
  transcript 尸档；runbook 自载长窗实证 **27% 无收口行**
  （「记忆漏口量化」判词在案）。
- ②**结构性事实不渡收口→重取证**：O-60720 场做 976 份真实
  export 普查，收口行只落「三层帽/16 锚绿」结论词；结构性事实
  （`final_metrics` 完场才写+per-step 只携增量）未渡——复审
  #60979 重扫 976 档重发现同事实才拒件。**已发生的生产取证
  在会话边界蒸发**，下棒为同一事实付第二次成本。
- ③**摘要机制系统性截断**：CLI history summary 自白
  「239 files (207 hidden)」——文件清单/支面枚举按件数截断，
  跨线程接续靠重取证补足（本线程实测）。

## 1. 巩固循环形态（题①——扫什么/拍距/产出/触发）

**扫什么（钦定原料面）**：
- ops_event **非量表**增量行（升件/处置/收口/复审/落地/候审/
  部署/参数调整/唤起系——日 ~200KB 语义密度面）；
- `会话收口`行+壳兜底残态（unit 亡无收口=巩固原料——猝死场
  死因归账恰是巩固该补的洞）；
- `fin_eng_lesson` pending 候选（教训矿未分流件）；
- 会话 export 档只取元数据（final_metrics/步数/角色——**全文
  禁喂巩固器**，做梦比醒着贵=直接违宪）。
- 不扫：量表原文行（已固化遥测）、export 全文、KB 条目（已
  是 canon 产物非原料）。

**触发=积累量∨定时先到**（MindMem「10 条记录触发」对 O 放大
到会话日量纲）：非量表行累计 ≥500 ∨ 收口行累计 ≥8 ∨ 距上次
巩固 ≥12h——先到先发；冻结期/零增量=静默不跑（静默=常态）。

**产出=`dream_card` 状态卡行**（ops_event `量表` ticket=
`dream_card`——append-only 修订径，零新表零 UPDATE）：

```
v=<fp> scope=<域键> rev=<n> sup=#<prev_id>|- asof=<ts> hz=<dur>
  | st=<巩固态文本——空格内下划线连写> ev=#<eid>,#<eid>,…
  | conf=<hi|mid|lo>
```

scope 机读域键=`esc_scope`∨`ticket#<id>`∨`<unit-role>`∨
`<venue>`∨`<族键>`；`ev=`=provenance 指针集回指 episodic
行 id（**每条 state 断言必携≥1 证据指针，无指针断言=废行不录**）；
`hz=`腐烂期声明（读面 stale 判据非删除令）。

**宿主**：LLM 巩固层=cognition 族新 cell `scripts/cognition/
dream.sh`（dispatcher 同族——**LLM 件禁进 escLoop/metricBeats
机械拍**）；机械巩固层（SQL rollup 零烧）可挂 dispatch 同拍
或 hunger 慢拍——器官增生判据：同数据面（ops_event 读）+异
生命周期（LLM 慢拍）+异宿点 → 准长新件，不塞既有 beat。

## 2. 两层分离纪律（题②——修订语义/冲突/腐烂）

- **episodic 层=ops_event append-only 一行不动**（铁律原封）。
- **mental states 层=dream_card 同为 append-only**——修订=
  `rev+1 sup=#prev_id` 新行，读面 latest-per-scope wins；
  零 UPDATE 零 DELETE（修订史同是可查事实）。
- **冲突合并**：矛盾卡共存合法（情境 scope 分离——「面试期
  想陪伴 ∧ 一般偏好独处」同存不矛盾）；consolidator 下版须
  引双方 ev 决出 ∨ 标 `conf=lo` 挂起；禁单方断言无 opposing
  证据引。
- **腐烂**：`hz=` 声明+读面 `stale=asof+hz<now`——stale 卡
  不删降权（回忆老化非焚毁；scope 卡默认 hz=72h，长结论卡
  `hz=inf` 仅判例级）；新证据抵即改版非过期等死。
- **修订禁线**：卡内断言必引证（ev=#id 集∪unit∪export 径）；
  consolidator 禁输出不可回指陈述——解读层可修订，事实层
  不动，指针链=两层兼容根基。

## 3. 按需检索替代全盘注入（题③——迁移路径）

**三层架构**：
- Tier-0 恒注（零烧）：`statecard.sh` 机械卡现状保留
  （~1KB——「现在怎么样」）；+dream_card 各 scope 最新卡
  显位小窗（≤4KB 帽——「巩固成什么」）。
- Tier-1 按需检索：`recall.sh` 扩双料面——KB 案卷（长记性
  判例）∪ dream_card（中期情景记忆），同一打分器同 TOPN；
  检索键面=esc_scope/ticket#/unit/venue/族键/时间窗五键
  （关键词词面命中——无向量基建不引 embedding 依赖）。
- Tier-2 直查：会话按 runbook SQL 自查明细（现状不动）。

**迁移路径（并跑→切换，禁一步到位）**：
① 影子期 ≥7d——dream_card 产出但注入面零动，对拍=卡内容
vs 会话实际取用；② recall 双料面统一入口；③ runbook 注入面
改「状态卡+检索指令」（runbook 全文 45.2KB 入卡只留任务相关
段——**目标冷启首消息 ≤15KB**，现 41.5KB）；④ 质量账上线。

**召回质量判据（机读）**：①引用率=收口行引 `dream_card#id`
占比；②stale 误引率；③冷启注入字节降幅（41.5→≤15KB）；
④重复发现率=复审/会话重跑已发生取证次数（对拍锚=O-60720
#60979 型重取证应归零）。
**与 KB 分工**：KB=长记性判例教训（只增不朽）；dream 卡=中期
情景记忆（工作状态/未决谱/域动态，可腐烂）——统一检索入口，
语料两库分存不合并。

## 4. 经济学（题④——做梦不能比醒着还贵）

- consolidator 模型档=**triage**（`cognition.model.triage`
  同源键——摘要归纳=扫描档复杂度；禁用 deep/max）。
- 每场巩固帽：输入 ≤80K tok（非量表滤后有界+超窗截断），
  输出 ≤6K；估产 输入~55K tok·d⁻¹（语义行滤后）≈4 场·d⁻¹
  ≈**280K tok·d⁻¹**。
- 日预算帽=owner 键 `cognition.budget.dream_daily_tokens`
  缺省 **400K**（=日预算 8M×5%）——「做梦不能比醒着还贵」
  机读钉死：dream 日耗 ≤ 醒着日预算 5%。
- 过闸：`budget_gate.sh` 同径 `role=dream`（统一入口零第二
  判径）；冻结期 `autonomy.enabled=false`→dream 不跑
  （Phase 0 不动），恢复归 Phase 3 独立小预算同规。
- **§4.3 对拍——显式修订提案**：现役 canonical「状态卡机械
  生成零 LLM 摘要，不为做梦另烧一份额度」——本档裁定：
  机械巩固层（Tier-0 SQL rollup）零烧**合规原词**；LLM 巩固
  层=显式付费层（§本段帽值），属对 §4.3 的修订提案——落地
  须业主令，本档预设计不擅改经济 canonical。
- 替代账：dream 卡的省额不在冷启注入（10K）而在**减少对
  `--continue` 重灌依赖**——达标判据=新会话占比↑、continue
  场均 prompt↓（现 p50 4M/场中 ~91% 为重计费窗口）。

## 5. 与现役四账页定夺（题⑤——替代/并存/改造）

| 账页 | 定夺 | 理由 |
|---|---|---|
| `self_narrative` | **改造并入** | 已是巩固循环雏形（唤起拍机械拼帧）——做梦器官=dream_card 巩固层作其后端；narrative 帧保形（字段面兼容），读径改「卡+末帧」混合，不废单行契 |
| `self_state` | 并存=原料 | 6h 机械快照=「现在怎么样」取向面——巩固器消费它，不产出它 |
| `self_aware` | 并存=原料 | 本体觉三问遥测——器官活性面非情景记忆 |
| `self_model` | 并存=原料 | 能力账翼（30d 成败三数）——巩固器消费翼读数 |

## 6. 种子参照逐条裁定（dream-organ-mindmem-ref.md 对拍表）

| MindMem 机制 | 裁定 | 理由 |
|---|---|---|
| ①每 10 条触发/20 轮窗 consolidator | **修订吸收** | 条数→非量表行≥500∨收口≥8∨12h 兜底；O 原料=ops_event 非对话窗 |
| ②情境 scope 状态共存 | **吸收** | scope 域键+矛盾共存+provenance 决出（§2） |
| ③按需检索>全盘注入（gold 50.65<MindMem 59.03） | **吸收** | 迁移径§3——「怎么用>有什么」是上下文税根修径 |
| 40 维角色 schema | **拒绝** | 角色扮演域设计；O 取 scope/state/evidence/conf/hz 五元子集 |
| trainable reasoner | **拒绝** | 无训练管道；triage 档 prompt 级足够 |
| 框架替换 episodic+mental 两层 | **拒绝框架吸收分层** | ops_event+canon 地基不动——分层吸收，替换拒绝 |

## 7. 与 cognition-economics.md 对拍表

| 经济 canonical 条目 | 本设计关系 |
|---|---|
| §2.3 统一入口闸 | `role=dream` 过 budget_gate 同径 |
| §2.4 在飞硬帽 | 巩固器同属 LLM 会话——三维帽同规适用 |
| §3.1 outcome 账 | 巩固产出=dream_card 机读行（量表面不升件） |
| §3.2 模型路由 | consolidator=triage 档钦定禁用 deep |
| §4.2 机械状态卡 | 保留不动；dream 卡=其巩固后端非替代 |
| §4.3 不为做梦另烧 | **修订提案**——机械层合规原词；LLM 层显式 5% 日帽，落地须业主令 |
| §0 成本公式 | dream 只压「继承历史」项；巩固器自身成本已入帽不超醒预算 5% |
| §5 分阶段恢复 | Phase 0 dream 不跑；Phase 3 独立小预算恢复同规 |

## 8. 施工边界（后续票交接面——本票零码面）

- 后续施工票四件：①机械巩固 cell `dream_rollup.sh`（零 LLM
  SQL rollup——可先行不依赖解冻）；②`dream.sh` LLM 巩固器+
  `dream_daily_tokens` 预算键+role=dream 入 budget_gate；
  ③recall.sh 双料面+五键检索；④runbook 注入面迁移+引用率
  质量账。
- 验收锚（后续票判据）：影子期对拍绿→冷启注入 ≤15KB→引用率
  可量→重取证率下降；`dream_card` 全行 provenance 指针可回指。
- 本票禁动清单照守：ops_event append-only 一行未动、零 schema、
  零码面、MindMem 40 维/trainable/框架替换三拒在案。
