# 「举一反三」器官预设计——跨域类推迁移 canonical 设计档

> 工单 O-60790。立项权=业主令 2026-11-13 五器官钦定（本件=第二器官
> 「举一反三」预设计，姊妹件 docs/designs/dream-organ.md）。
> 交付面=canonical 设计档（docs-only）——禁 schema/码面，施工归后续票。
> 裁定日期 2026-12-04；复审归既有候审行。

## 0. 取证账（禁纸上设计——三头实案在案）

### 0.1 弱类推面全谱（现役隐含跨域引用面）

| 面 | 机制 | 跨域性实证 |
|---|---|---|
| `recall.sh` 召回 | 未决升件→esc_scope/esc_class 原子词+note **ascii** 词→KB 词面命中 TOP8 | 跨域命中只在「命中词恰是条目 keywords」时偶发——非设计面是巧合面 |
| KB frontmatter | `keywords:`+`scope:` 多域标签+`evidence_refs:` 分型指针 | 626 工程条目 scope 中位 **4 域**（51 条 2 域/186 条 3 域/210 条 4 域/71 条 5 域+）——作者已在条目内手工标跨域适用面 |
| `fin_eng_lesson` 矿脉 | signature=`升件:<esc_class>:<esc_scope>` 等值聚类 cluster_n | **域内复掉已挖**（ledger_diff_okx_USDT 73 簇/okxgrid_verdict_scale_fail 68/mt5_USD 43）；签名等值→**跨域机制复簇结构上不可见** |
| `semantic:*` 键 | `semantic:<slug>` 口径判例绑一切适用面 | `semantic:econ-cmc-trx-vs-company`（TRX 域界禁入公司损益任何口径——一次裁定绑周报/KPI/Earn 基线/汇报四面）+`semantic:grid-rangbreak-response-law`——**最接近现役类推机制的键形** |
| 族标签 | scope 内含 `粒度错配族`/`方向族`/`订单族`/`探针族` 等 | 5+4+4+3+3+… 非正式族标在册——族概念已发芽无机读契约 |

### 0.2 同坑异域复掉实案（类推需求证——非不足）

| 机制族 | 跨域实案（≥2 域各钉一件） | 病灶共性 |
|---|---|---|
| **方言族**（同名 token 跨界契约不同）35 件 | `binance-dci-surface-dialect`[trading/binanceexec,dcd 分派]；`connect-wire-protojson-camelcase-vs-go-tag-snake`[connect RPC,dashboardv1]；`bridge-predicate-misses-normalized-legs`[采集订阅,桥投影,basis/dcd 现货腿]；`dialect-same-name-different-contract`[OKX/XM canonical] | 同名不同券——键过边界即换约，对拍锚缺=错配自动化 |
| **单源误信族** | `arch-import-audit`；`equity-caliber-multi-consumer-drift`[guard,risk,okx 权益现读]；`esc-writepath-dual-track-ticket-gate-bypass`；`datedfut-leg-phantom-cashflow` | 唯一读源被当真值——源缺席/漂移=下游全链失明不自知 |
| **粒度错配族** | `aggregate-fingerprint-pooled-as-truth`[ledger,nav,budget,cex——94 桶腐败 2.3× 虚增]；`aggregate-fanout-into-rows`[对账扣减,多维池记账] | 聚合量被当行级真值分发——同根因在账簿/预算/对账三面复掉 |
| **口径漂移族** | `equity-caliber-multi-consumer-drift`；`probe-predicate-null-anchor-seat-scope`[cmd/core,ledger,esc_class] | 定义随消费者漂移——同一字段在不同读面口径分叉 |
| **双真相源族** | `eval-card-as-proposal-bridge-gap`[projector,research,md 双池]；`gorun-daemon-stale-after-ff`；`pnl-phantom-one-sided-clear-leg` | 两份同源状态脱链漂移——投影/守护/损益三面同根 |

**结论**：类推需求**实证充足**——五族实案，坑先在一域出血、数月后异域复掉
是常态（粒度错配族两案隔月，方言族 35 件逐年攒）。「同一机制换个域再掉一次」
=经验库最大的结构性浪费。

### 0.3 dream_card 原料面对拍

dream_card 现役（产线在跑 44+ 行）:`scope=<域键>` 五键（esc_scope∨
ticket#∨unit-role∨venue∨**族键**)+`st=` 态文+`ev=` provenance+
`conf/hz`。**族键槽位已钦定在 scope 词表**——类推卡不需要新记忆面，
`scope=mech#<slug>` 即合法 scope。episodic 原料（ops_event 语义行+
fin_eng_lesson+KB 正本）=三层原料栈不动，类推只在其上长映射层。

## 1. 题①——类推的操作定义（域键+相似键，禁纯语义手感）

**域键=复用既有词表，不新造轴**。三轴正交：

- `cls` 类轴=esc_class 原子词（对账/venue/部署/唤知/审计/观测盲/断流/
  商业产出/守卫环/孤儿账/票桌孤儿/巡检闸…，fin_eng_lesson signature
  第二段同源）
- `ven` venue 轴=okx/binance/mt5/cmc/xm/dcd/…（esc_scope/note 域词同源）
- `fn` 功能面轴=ledger/nav/probe/writepath/prompt/bridge/exec/…（KB scope
  域词+代码路径前缀同源）

条目域集=scope 标签轴并集（现中位 4 域——作者已在标）。

**「相似」=结构键匹配非词感**：坑的机制不变量机读钉死为 `mech` 键——
`mech#<slug>` slug 族键（如 `mech#同名不同券`/`mech#聚合当真`/`mech#单源失明`
/`mech#口径随消费`/`mech#双源脱链`）。匹配判据：

```
类推候选成立 ⟺ 两条目 mech 同 slug ∧ 域集不重合（cls∨ven∨fn 任一轴异域）
```

机制词非 LLM 现场发明——**slug 走登记册**（§3 闸面）：既有条目的 mech
归属在 KB frontmatter `mech:` 字段显式声明（作者/裁定席写），新 slug
须 ≥2 条目跨 ≥2 域实证方可注册（单域单案不成族——「举一反三」的「三」
就是≥2 实证的机读钉死）。

## 2. 题②——机制选型（三案对比裁定）

| 案 | 成本 | 精度 | 幻觉率 | 裁定 |
|---|---|---|---|---|
| A 显式类比图谱（坑→mech→可迁移域，KB frontmatter `mech:`+索引重编列） | 低（frontmatter 约定+回填分期） | 高（人/裁定写，结构键机查） | 低 | **吸收=骨架层** |
| B 召回层加深（recall 两阶段同族扩展） | 低（打分器加一阶段） | 中高（slug 机配不猜词） | 低 | **吸收=消费层** |
| C dream_card 巩固期 LLM 派生 | 中（梦径同预算内） | 中低（LLM 「看着像」高发面） | **高** | **拒为主径——降为提案输入** |

**裁定=A 骨架+B 消费双层机械径为主，C 只作提案源**：

- 类推的**断言权**归 canono 写径（KB 作者/裁定席/矿工提案）——跨域断言
  是判词不是联想，LLM 只产候选草案走既有 pending→裁定流，**禁直落**。
- 显式图谱=mech 键本就已是 scope 域词的精化（`粒度错配族`→`mech#聚合当真`
  只是族标机读化+登记册化），骨架成本≈字段约定+回填非新建。
- recall 两阶段是消费类推的唯一冷启动径（§4），不加深则图谱死库。

**为何 C 不为主径**：类推恰是 LLM 幻觉最高发面（spec 原话「看起来很像
≠同构」）——把断言权交给巩固器=把幻觉源接到权威记忆面，方向反了。
C 的合法位=巩固器扫 episodic 发现「疑似同机制异域簇」→起草 analog
候选行→pending 裁定席——产的是**提案不是断言**。

## 3. 题③——防幻觉闸（证据强制面，对照 dream provenance 加严）

dream 闸=每断言 ≥1 ev 指针回指 episodic。类推断言更险，闸加严一格：

- **`ev` 指针按域分引**：类推断言（KB `mech:` 声明∨analog_card）必携
  **≥2 域各 ≥1 指针**——`ev=#src_id,#dst_id…` 域内不并凑（源域实例+
  目标域实例各回指 ops_event/KB 正本）。单域多指针≠跨域类推=召回词
  命中非族断言。
- **两级断言界**：`类推`（双域实证齐，裁定/作者写=可用作判据引）vs
  `类推候选`（源域侧有证、目标域无证——`conf=lo` 只进召回提示位，
  禁作闸件判据引、禁进收口「已防」口径）。候选升格=目标域实案落账
  后补 ev 指针改级——**机械改级禁手感**。
- **slug 登记册防造词**：mech slug 册=docs/工程经验库/索引.md 机械
  生成列（kbgen 同径再生物）+新 slug 入册闸=≥2 条目跨≥2 域 ev 齐；
  LLM/会话不得自造 slug 入册（自造词进 pending 人工径）。
- **过期与腐烂**：analog 断言随底层条目 `last_verified` 走——源条目
  stale 则其类推降级 conf 一档（机制被证伪=全族断言连带降权，防
  「祖传染色体」式死断言）。

## 4. 题④——产出与消费（落面+触发+防刷屏）

**产出面（三落点全复用，零新表）**：

| 件 | 落面 | 形 |
|---|---|---|
| mech 归属声明 | KB frontmatter `mech: [<slug>]` | 作者/裁定写，schema_version 内可选段 |
| slug 登记册 | docs/工程经验库/索引.md 生成列（kbgen 同径） | 再生物非手写——slug↔条目双向可查 |
| analog 断言卡 | `量表/analog_card`（dream_card 同契 subset） | `scope=mech#<slug>` st=机制不变量+适用域集 ev=跨域指针集 conf/hz 同契 |

**消费触发（四触点，按部署序）**：

1. **recall 两阶段扩展**（一期核心消费径）：stage-1 现径域词命中→
   收集命中条目 mech slug→stage-2 拉同 slug 异域条目入 TOP8 尾槽
   （标 `类推` 前缀+conf 级）。**防刷屏=同帽共享**：TOP8 总帽不变，
   主命中优先、类推槽 ≤2 位，无 mech 命中=零槽零噪（benny 沉默律）。
2. **冷启动小窗**：statecard/analog 小窗挂 Tier-0——「现役 mech 族
   N 族×M 条目」一行计数位（非内容注入，防膨胀）。
3. **矿工起草增强**（二期，不动现役面一行——契约先定义）：矿工簇
   signature 升件行拟 pending 时，附候选 mech slug（stage-1 同源匹配）
   →裁定席受理时一并裁归属——**矿工行加提示段不加判词权**。
4. **施工票/冷启动会话自查**（二期 runbook 段）：`mech` 键五键检索
   面并入 recall 检索键词表（esc_scope/ticket#/unit/venue/族键 钦定
   五键第六位=mech slug）。

**valence**：类推槽不进 ops_esc_pending（提示面非升件面）——唯一升件
径=analog 候选达「目标域疑似实例」证据阈时落 `升件:类推:` 行，
valence=50 中位（同常规升件面，族闸键不另设）。

## 5. 题⑤——经济学（照 dream 5% 范式）

| 层 | 频/档/帽 | 账 |
|---|---|---|
| 一期（mech 声明+索引列+recall 两阶段） | 纯机械 | **零 LLM 烧**——frontmatter 约定+打分器一阶段，与 §4.3「不为做梦另烧」零张力 |
| 二期 LLM 提案面（巩固器扫 episodic 产 analog 候选草案） | 骑 dream 径：同 consolidator 同 triage 档——**不设独立日帽**，在 `dream_daily_tokens` 400K 内计 `analog_propose` 子账（dream_run 行载 analog=cand_n） | 提案量预估 ≤2/场——episodic 同料面复扫边际成本≈0 |
| 裁定消费 | 既有 pending→裁定席流 | 零新增席位零新拍距 |

过闸口径：二期 LLM 面同 `budget_gate.sh role=dream` 一径（类推提案=
做梦的一件产出物，不是独立器官预算）；一期机械面零闸面。**「举一反三
不能比做梦还贵」=直接钉在 dream 帽内**——独立帽=伪需求拒。

## 6. 对拍表（dream-organ/cognition-economics 钦定面对拍）

| 面对拍项 | 裁定 | 理由 |
|---|---|---|
| dream_card scope `<族键>` 槽 | **复用** | `scope=mech#<slug>`=族键槽钦定实例——零新记忆面 |
| provenance ≥1 ev/断言 | **加严** | 类推=双域各≥1（§3）——单指针够做梦不够类推 |
| 矛盾共存+conf 决出 | **复用** | 类推候选 vs 实证断言同 conf 级序承袭 |
| `hz=` stale 降权 | **复用+连带** | 源条目 stale→类推连带降权（§3 末条新增面） |
| recall 五键检索 | **扩第六键** | mech slug 入检索键词表（二期消费面） |
| Tier-0 恒注小窗 | **复用** | 族计数一行位（§4 触点②） |
| econ §4.3 不为做梦另烧 | **合规** | 一期零烧；二期骑 dream 帽不设独立帽 |
| budget_gate 同径 | **复用** | role=dream 内计子账，零新 role |
| 触发窗（≥500∨≥8∨12h） | **复用** | 类推提案随巩固拍，不独立触发 |

## 7. 分期落地排期（施工归后续票）

| 期 | 件 | 依赖 |
|---|---|---|
| 一期（先跑零烧面） | ①KB `mech:` 字段约定+五族回填（方言/单源/粒度错配/口径漂移/双源——本档 §0.2 实案集即种子）②索引.md kbgen mech 列③recall 两阶段同族扩展④`量表/analog_card` 帧契启用 | 零依赖——本档过审即立票 |
| 二期 | ⑤巩固器 analog 提案段（骑 dream 输入面）⑥`升件:类推:` 证据阈径⑦矿工起草附候选 slug 提示段⑧mech 第六检索键 | 一期 mech 册 ≥10 条目实证后立（骨感期不养提案面） |

**失败判据/停损**：一期跑 30d 若「类推槽命中→会话实际引用」率
<5%（session_inject/dreamq 同径质量账可量）→回撤 stage-2 保骨架
（mech 册仍是检索资产不白搭）；LLM 提案面 30d 候选采纳率 <10%
→提案段撤（C 面幻觉率实测证伪即杀）。

## 8. 不做清单复诵

- 不动 recall/canon/教训矿现役面一行（本档契约，改动归施工票）；
- 不造无实案需求——§0.2 五族实案即需求本证；
- 不引外部框架全盘——MindMem/知识图谱/RAG 面可引概念，裁定逐条
  （图谱骨架吸收=frontmatter 键非图库；embedding 拒=词面径够）；
- LLM 断言权不收——类推断言归 canono 写径，LLM 只产 pending 草案。
