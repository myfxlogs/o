# 规模阶梯 active 执行面 canonical（O-70510 · 波次二 C2）

> 前置：`evidence-ladder.md`（C1 档源判据）+ `evidence-ladder-acceptance.md`
> （shadow 验收审计——本文件 §4 自翻闸消费其判据面）+
> `allocator-shadow.md`（D2 应配线——cap 三线之一）。
> 本文件=「证据变硬才加仓，证据变坏自动降级」从 shadow 观察接到
> 仓位执行面的唯一 canonical。

## 0. 硬边界

- **档源唯一**：执行档=sug 档镜像+封顶律裁剪——证据判据零重算
  （evidence_ladder 末帧 `sug=`/`lvl=` 段机读直引，禁第二判据副本）。
- **写径唯一**：`ladder.st./stt./cap.`、`gate.kill.`、`c2.active`
  全走 `config.Client.DMSet`——参数调整账行必携证据锚
  `evl#<evidence_ladder 帧id>`；裸写 app_config=违例。
- **三线只压不抬**：cap=min(alloc_shadow 应配 sh=, alloc_inputs
  cap= 硬线 q=ok, riskunit f_active 帽反解)——每线独立缺席=豁免
  不编值；唯应配线缺席=禁升档（无分母不虚构分配）。
- **封顶律**：样本不足族（lvl≤2）有效档永≤probe——不因短期盈利
  放大；sub-live 三档（dormant/paper/probe）cap=probeUSD 档基线
  （probe 级开仓=证据采集面，cap=0 会永冻证据环——dormant 族
  靠探针仓攒证据是设计本意，retired 才是停开仓档）。
- **存量仓处置不并本票**：retired=停开仓（gate.kill+cap=0 双闸），
  已开仓位的平仓/减仓归既有 lifecycle/guard 路径。

## 1. 七档状态机（ladderexec_state.go 纯函数）

```
dormant → paper → probe → live_small → live_scaled   （五档=sug 镜像）
                ↘ cooling:<holdTier> ↗               （降档冷却防抖）
                ↘ retired                             （退役锁态）
```

| 迁移 | 判据 | cap |
|---|---|---|
| 首见/未管 | 直接落 sugEff 档 | 按档基线+三线 |
| 升档 | sugEff>cur 且 should 线在 | min(三线) |
| 升档拒 | should 缺席/NaN/≤0 | 持原档帽重算（拒升不动存量帽语义——三线漂移仍跟） |
| 降档 | sugEff<cur 单拍即收 | **即算即落收紧**（对称律）→态=cooling:<eff> 起算冷却 |
| cooling | dwell<cooldown：升/平=hold 冻结；再降=即收紧重算起点；dwell≥cooldown=全量采纳 sugEff | 持档基线重算 |
| dormant 滞留 | stt 满 retire_days 且 sugEff=dormant | →retired+gate.kill=true+cap=0 |
| kill 真 | 恒压 retired（含已 retired 幂等） | cap=0 |
| retired 复活 | kill 清 ∧ sugEff≥probe | →effState（kill_cleared_evidence_back） |
| 帧缺段 | sug=-1 无新证据 | hold 原档，cap=NaN 哨兵=保原帽不写 0 |

封顶律执行点=`lxEffTier(sug,lvl)`：lvl≤2→≤probe(2)、lvl=3→≤live_small(3)、
lvl≥4→≤live_scaled(4)——与 sug 取小。

## 2. cap 三线（ladderexec_book.go 读段）

| 线 | 源 | 缺席语义 |
|---|---|---|
| should | alloc_shadow 末帧 `sh=` 段（帧龄≤c2.alloc_stale_hours=30h） | **升档必需**——缺席=refuse 行（why=should_missing） |
| alloc | alloc_inputs 末帧 `cap=` 段 v1 q=ok（同龄界） | 豁免不入 min |
| risk | `riskunit.fam.<tmpl>.f_active`→`riskcap.ResolveRUnit` 反解 n_cap×uNot（NAV≤0/键缺=豁免）；仅 strat: 族有 tmpl 语义，bot/earn 豁免 | 豁免不入 min |

probeUSD=min(`exec.probe_notional_usd`,`risk.max_notional_usd`)——
与六 opener 现行双帽同式（两键皆读成才取小，缺一=该键值，双缺=0
fail-closed 与 opener 同律）。

## 3. 量表帧契约（ticket=`ladder_exec`，拍节 c2.beat_hours=2h）

`v=<fp> mode=<shadow|active> evl#<帧id> nav=<usd> ins=<缺席词> flip=<判词> fam=<key> cur=<档> nxt=<档> stt=<epoch> sug=<档> eff=<档> lvl=<n> cap=<usd> do=<hold|up|dn|kill|refuse|revive> why=<判词> kill=<0|1> | …`

- `evl#`=阶梯帧 id 证据锚（不入指纹——id 恒变会破同纹抑闸）。
- `ins=` 缺席词表：`evl_frame/evl_stale/ash_line/ain_line/nav/probe_key/cur_read`。
- `cap=nan`=frame_absent 保原帽哨兵（帧缺段不虚构帽值）。
- 指纹=mode+nav+全族判定字段（cur/nxt/sug/eff/lvl/cap/do/why/kill）
  ——判定变=新现实自报，时序推进（stt）不刷帧。

## 4. 双模运行（c2.active）

| 模式 | 状态载体 | 写径 | 自翻 |
|---|---|---|---|
| `c2.active=false`（缺省） | **帧流即账本**——末帧 `nxt=/stt=` 逐族回读为虚拟执档（零配置写对照拍）；kill 位仍读 app_config 真源（人工闸 shadow 期即显形） | 零写 | `lxFlipCheck` 逐拍判 |
| `c2.active=true` | app_config `ladder.st./stt./cap./gate.kill.` 真源 | DMSet 唯一径（态变/帽变/退役闸三判定位） | — |

**自翻闸**（业主令 2026-12-07 激活裁决归 O 自裁非业主点头）：
对照窗=ladder_exec 帧数≥`c2.min_frames`(48) ∧ 最老帧龄≥`c2.shadow_days`(7)；
不变量逐拍机器校验——cap 有限非负、sub-live 档 cap≤probeUSD、
幂等（输出态喂回状态机=不动点）、降档对称（单调收紧桩测在册
`ladderexec_state_test.go` check_all 戳链实证）。全过→
`DMSet c2.active=true` 参数调整行载逐条判定结果；任一违例→
`flip=pending_invariant:<viol>` 留帧不自翻。

## 5. 执行面消费点

| 消费面 | 读键 | 语义 |
|---|---|---|
| 六 opener min 帽链（open/open_dir/margin_open/basis_open/cfd_open/xvenue） | `ladder.cap.strat:<tmpl>.usd`+`gate.kill.strat:<tmpl>` | 第三 cap=族级仓位上限；kill→显式拒「retired 档」；cap≤0→显式拒（dormant/paper 停开仓合法值）；键缺=让位不株连既有帽链；读败=fail-closed |
| okxgrid 判决环（verdictBots） | 末帧 sug→tier（bot:<ven>:<inst>）；`gate.kill.bot:*`/`ladder.cap.bot:*.usd` | 判加须 tier≥`okxgrid.scale_min_tier`（缺省 live_small）∧ inst 实配+新增≤cap；kill 压过常判/判加改判 vStop（判词优先级：vStop/vBandStop 安全件>阶梯闸——破带急停直通不等滞回）；帧缺/超龄 48h→tier=-1 fail-closed 永不放大 |
| earn 族 | — | 本票无 earn 开仓帽消费面（earn=被动计息无开仓动作；cap 键照常落账备未来消费） |

## 6. 配置键册（app_config c2.*/ladder.* 全 dm 域 DMSet 可写）

| 键 | 缺省 | 语义 |
|---|---|---|
| `c2.active` | false | 执行拍开关（自翻闸产物） |
| `c2.beat_hours` | 2 | 拍节（gaugeDue 指纹闸间隔） |
| `c2.frame_stale_hours` | 30 | evidence_ladder 帧龄界 |
| `c2.alloc_stale_hours` | 30 | alloc_shadow/inputs 帧龄界（超龄=该线豁免） |
| `c2.cooldown_hours` | 24 | 降档冷却窗 |
| `c2.retire_days` | 30 | dormant 滞留退役窗 |
| `c2.shadow_days` | 7 | 对照窗天数（自翻判据） |
| `c2.min_frames` | 48 | 对照窗最少帧数（自翻判据） |
| `ladder.st.<fam>` | — | 执档（机器写；cooling 携 `cooling:<holdTier>` 编码） |
| `ladder.stt.<fam>` | — | 入档 epoch |
| `ladder.cap.<fam>.usd` | — | 族级帽 USD（opener/网格消费面） |
| `gate.kill.<fam>` | — | retired 闸（true=停开仓） |
| `okxgrid.scale_min_tier` | live_small | 判加档下限（档名→序数） |

## 7. 验收锚（本票桩测在册）

- `ladderexec_state_test.go`：封顶律/三线上界/首见/升降/cooling
  三支/dormant 退役/kill 压制/复活/帧缺段/冷却编码往返——7 案。
- `ladderexec_beat_test.go`：shadow 零写+帧流虚拟态跨拍续接+
  active DMSet 三键+参数调整账行+二拍幂等零写+降档对称/退役闸/
  should_missing 拒升+opener 第三 cap 四态——5 案。
- `okxgrid/ladder_test.go`：tier 帧龄 fail-closed/kill·cap 批读/
  安全件直通/判加档闸帽余量——6 案。
