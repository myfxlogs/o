# 证据→规模阶梯 shadow 验收审计 canonical（O-60490）

> C1 shadow 阶梯（`docs/designs/evidence-ladder.md`）在产但无独立验收审计。
> 本文件=审计面 canonical 唯一真源；执行面=`cmd/core/evlaccept.go`
> （只读复算量表拍——零闸接零决策零回写，对 C1 语义零改动）。
> 审计对象=生产 `ops_event` 已落 `evidence_ladder` 量表帧：同一批字段
> 重走判据链，对拍「当时实际发出什么」与「按 canonical 应发什么」。

## 0. 硬边界

1. **只读复算**——审计只读 ops_event 史+config 键，写面唯一=`evl_accept`
   量表帧。不触碰 C1 判据/枚举/写径，不改任何升降档语义。
2. **复算对象=判据层保真度**——「同一记录输入，判据链是否输出当时发布
   的 lvl/rsug/sug」。证据产源（SQL/簿面）本身的正确性不在本审计口径内
   （那归各源自身账面），但产源读败/缺席属审计可见面（`fam_absent`）。
3. **禁叙事代复算**——验收结论一律由机读字段推导（hit/mism/eg/mi），
   任何人读结论须能由量表帧字段逐格复核。
4. **审计≠建议消费面**——`mv=up/dn` 只述「shadow 当时建议与现档的距离」，
   不构成任何 tier 动作授权；进入 active 的裁定链归 C2 另票。

## 1. 复算口径（recompute protocol）

审计读 ops_event 末 `audit_frames+12` 行 `evidence_ladder` 帧（新→旧），
对末 `audit_frames` 帧逐帧逐族复算：

```
note 段字段 ──重建──▶ evladder.Input ──▶ lvl' = Level(in, th)
                                        raw' = Suggest(lvl', in, th)
      严格早于本帧的历史行(≤12) ──▶ prev', streak' = evlHistOf(hist, key, raw')
                                        sug' = NextTier(prev', raw', streak')
对拍: lvl'==lvl ∧ raw'==rsug ∧ sug'==sug → rc=match
      否则 rc=mismatch:<字段csv>（字段∈{lvl,rsug,sug}，csv 列全部异字段）
```

重建映射（段字段→Input，缺一不得虚构——NaN 即 NaN）：

| 段字段 | Input 落点 | 备注 |
|---|---|---|
| `n=<c>/<e>` | Stat.ClosedN=c, Stat.EntryDays=e | 真簿双维 |
| `w` | Stat.Wins | |
| `wl`/`t`/`mr`/`nn` | Stat.WilsonLB/TStat/MeanR/NeedN | `nan` 原样保留 |
| `pd`/`pnet` | Stat.PaperDays/PaperNetUSD | 纸面代理证据 |
| `reg=<n>/3` | Window.RegimeMask=低位 n 置一掩码 | Level 只消费置位数，掩码形状无关 |
| `ad` | Window.ActiveDays | |
| `frac` | —（不复用——回放以 ad/windowDay 重算，防舍入回声） | 仅作旁证字段 |
| `surv`/`dead` | Time.SurvivalDays/RetireEvents | |
| `net` | Cost.NetExpect | `nan`→NetPos 视 false（与 Level 同语义） |
| `act`/`lvl`/`rsug`/`sug` | TierRank 解析（对拍目标，不入 Input） | |
| —（隐式） | Time.WindowDays=cfg.windowDay | 段内无窗长字段——取当前 config 同源值 |

滞回复算=`evlHistOf`——`evlHistory` 的内存孪生，同 12 行窗同语义：
prev=首个命中段的 sug；streak=连续 `rsug≥raw'` 拍数；族在紧邻前帧缺席=史断。

## 2. 量表帧契约（ticket=`evl_accept`，拍节同 gaugeDue 纹闸）

```
v=<fp> frames=<K> fams=<n> hit=<m>/<tot> mism=<n> up=<n> dn=<n> hb=<n>
   absent=<n> stale=<n> verdict=<clean|fail:<why>> cx=<key>:<fields>@<fidx>,…
| fam=<key> hit=<m>/<n> rc=<match|mism:<fields>> mi=<csv|-> eg=<csv|->
   mv=<up|dn|hold> hb=<0|1>
| …（每族一段，序=族键字典序——同枚举 ORDER BY 1 序防漂移）
```

- `frames`：本拍实审帧数（≤`evidence.ladder.audit_frames`，缺省 5）。
- `fams`：末帧∪当前枚举的族并集数。
- `hit`：全审帧全族段 rc=match 命中/总段数（多拍聚合命中率）。
- `cx`：反例清单——mismatch 族逐格列 `key:字段@帧序`（帧序 0=最新），
  上限 8 条，超出省写但 mism 计数不减。
- `verdict=clean` ⟺ 零 mismatch ∧ 末帧零 fam_absent ∧ 零段解析异常 ∧
  枚举读面可用。否则 `fail:<why>`，why∈{mismatch,absent,parse,enum_error}
  csv——`enum_error`=`evlSubjects` 枚举读败（absent/stale 不可知禁按零计
  出 clean——禁安全阳性同律）。

## 3. 词表（钦定枚举——新词须先改本表）

`mi=`（missing_input——输入完整性缺口）：
`stat_nan`（判据链统计字段 NaN：wl/t/mr 任一 NaN 且族有真簿样本）、
`cost_nan`（net=NaN——成本后收益维缺席）、
`fam_absent`（当前枚举在但末帧无段=产源读败跳族）、
`fam_stale`（末帧有段但当前枚举无=族已退役/枚举漂移——计 stale 不入 fail）。

`eg=`（evidence_gap——距达标缺口，描述证据薄度非故障）：
`real_thin`（ClosedN<min_closed_n ∨ EntryDays<min_entry_days）、
`paper_thin`（PaperDays<min_paper_days）、
`paper_neg`（纸面够但 PaperNetUSD≤0）、
`regime_thin`（reg<min_regimes）、
`surv_thin`（SurvivalDays<min_survival_days）、
`frac_thin`（activeFrac<min_active_frac）、
`stat_thin`（真簿在但 wl<req ∨ t<req ∨ NaN——L4 判据不达）、
`cost_neg`（真簿在且 NetExpect≤0——成本封顶将钳位）。

`mv=`（would-move——shadow 发布建议与现档距离）：`up`（rsug>act）、
`dn`（rsug<act）、`hold`（持平）。
`hb=`（hysteresis_block）：rsug>sug=升档建议被滞回闸按住；降档 rsug<sug
不可能（NextTier 直通），故 hb 恒=滞回拦升档实证。

## 4. 验收判据与 active 前提

C 线进 active 状态机施工前提（本审计供给的机读答案面）：
1. `verdict=clean` 连续在窗——判据层发布与复算零漂移；
2. `fam_absent`/`stat_nan`/`cost_nan` 收敛（产源覆盖足够）；
3. 滞回件行为非对称在案（升档需连续建议首末帧跨 up_hold_hours=48h 墙钟、降档直通——O-70500 墙钟裁定）；
4. eg 词表稳定可读——缺口全部有名无黑盒。

**active 落地注记（O-70510 C2）**：执行面已施工=`docs/designs/ladder-exec.md`——
`c2.active` 缺省 false 跑 shadow-validate 对照拍（帧流虚拟态零配置写），
`lxFlipCheck` 自翻闸机器消费本节判据面（对照窗帧数+帧龄+cap 不变量+
幂等+降档对称全过→DMSet 自翻，业主令 2026-12-07 激活裁决归 O 自裁）。

**当前取证结论（首拍锚）**：对生产末 3 帧逐族手工复算全一致
（bot surv=12<60→L2 且 net<0 封顶 paper；earn surv=43<60→L2 probe；
dir_perp_mom n=9/3 真簿双薄→L1；funding-hedge entry=4<5→L0；
stake-carry 纸面净≤0→L0）——判据层保真度在案。已知精确缺口：
① 滞回墙钟强度——帧频由指纹闸驱动（证据微变即报，生产实测 ~5min/帧），
「连续 3 拍」墙钟≈15min 远弱于 20h 名义拍×3；canonical 拍数语义在案
但进 active 前须另票裁定墙钟语义是否收紧；
② L3/L4 路径尚无生产证据覆盖（现役全族 lvl≤2），其判据正确性现由
纯测+本审计 mismatch 检出面共同支撑；
③ `stat_nan` 常态族（wl/t 随薄样本 NaN）属预期态非病灶——mi 词表
如实上报，fail 判据不含此项。

## 5. 差异矩阵（canonical vs 实现，本票取证落格）

| # | 面 | canonical 口径 | 实现实况 | 定性 |
|---|---|---|---|---|
| 1 | Level 瀑布 L0-L4 | §3 四维判据 | `evladder.Level` 逐条对应 | 一致 |
| 2 | Suggest 成本封顶 | §4.2 | `Suggest` NetPos∧NetExpect 钳 | 一致 |
| 3 | 滞回非对称 | §4.5 升 3 拍/降直通 | `NextTier`+`evlHistory` | 一致 |
| 4 | 滞回输入 | 连拍判 `rsug` 非 `sug` | evlHistory streak 读 rsug | 一致 |
| 5 | 帧频/墙钟 | 拍节=20h 名义 | 指纹闸随证据微变即报，实测 ~5min/帧 | **语义缺口①** |
| 6 | WindowDays | 判据需要 | 段内无字段——config 同源重构 | 一致（派生字段） |
| 7 | RegimeMask | 判据消费掩码 | 段内只载置位数 reg=n/3 | 一致（计数等价） |
| 8 | frac | 判据需要 | 段内 'g'4 舍入值——回放重算 | 一致（禁复用舍入值） |
| 9 | 族读败 | 产源义务 | 跳族静默——帧无段无标 | **审计可见面 fam_absent** |
| 10 | dead/mr/nn | 决策层未用 | 段内照常载（信息位） | 一致（不复算） |
