# shadow 组合分配器 canonical（O-60750 波次二 D2）

> 性质：**纯 shadow**——定期产出「组合层资本应该如何分配」的建议
> 帧，与实配对比落差分账。**零执行、零钱径、零配置回写**（业主令
> 2026-12-04：shadow 不等 C 线验收——产出对比数据本身即验证料）。
> 冻结/解冻态均机械落帧（量表探不挂自治闸）。

## 0. 定位——D1→D2 边界

D1（allocin，O-54616）=输入装配：逐族六维卡量表 `alloc_inputs`
（net/risk/cap/corr/liq/cost×quality 四态）。C1（evladder,
O-54608）=证据→规模阶梯量表 `evidence_ladder`（lvl/sug 机读段）。
D2=**消费两帧**算应配——禁重读证据源、禁第二套枚举、禁 NAV 重造：
输入=已发帧机读段（D1/C1 契约即接口），实配=台账直读（轻量三查）。

## 1. 公式——五级约束链（钦定唯一径）

族 i 应配 `sh_i` 依序过五级（每级只压不抬——单调性结构保证）：

```
sh0_i = NAV × w(lvl_i)                    证据权重（lvl=-1 无证据→0）
sh1_i = min(sh0, cap_i)                   cap.q=ok 且 cap>0 时封顶       [bnd=cap]
sh2_i = min(sh1, max_risk×NAV×unot/run)   risk.q=ok 且 run>0∧unot>0     [bnd=risk]
        —— 隐含风险 (sh/unot)×run ≤ max_risk×NAV 反解（Vince n=fE/R 逆径）
sh3_i = sh2 × (cluster_max×NAV / Σ_clu sh2)   同 corr.cluster 簇合计超帽
        →簇内 pro-rata 压（cluster 空=独簇免）                        [bnd=clu]
sh4_i = sh3 × (venue_max×NAV / Σ_ven sh3均摊)  venue 均摊合计超帽
        →该 venue 分摊族 pro-rata 压                                  [bnd=ven]
```

- `w(lvl)`=`allocator.weight.l0..l4`（缺省 0/0.02/0.06/0.15/0.25—
  —单调非降；lvl=-1 无证据→w=0 不给应配）。
- 多 venue 族（strat 跨场）应配**均摊**到各 venue 计帽（保守向——
  全摊单 venue 会虚高集中度，按 venue 均分是中性保守口径）。
- 全键 `allocator.*`（dm 域）——venue 帽直引 `riskcap.venue.max_pct`
  同源不重复立键；`allocator.cluster_max_pct`（缺省 0.40 同
  coin.max_pct 量级）、`allocator.max_risk_frac`（缺省 0.05——
  组合单族最大可信亏损占 NAV 比，保守向）、`allocator.beat_hours`
  （缺省 20h 对齐 D1 拍）、`allocator.frame_stale_hours`（缺省 30h
  ——输入帧超龄→insuff=inputs_stale 如实标仍照算不落空帧）。

## 2. 输入契约

| 输入 | 源 | 缺态径 |
|---|---|---|
| lvl | 末帧 `evidence_ladder` seg `lvl=` | 帧缺→insuff=evl_frame 全族 sh=0；族缺段→lvl=-1 sh=0+insuff 注 lvl_miss |
| runit/unot/cluster | 末帧 `alloc_inputs` seg `risk=`/`corr=` 段 | 帧缺→insuff=card_frame 各 bound 豁免+insuff 注 card_miss；维 q≠ok→该级豁免不虚构 |
| cap | 同帧 `cap=` 段 q=ok | q≠ok/NaN/≤0→豁免（不封顶非编值） |
| NAV | rcpNAV 同源（md_equity_curve ccy='NAV' 最新帧） | 缺/≤0→insuff=nav 全族 sh=0 仍落帧 |
| 实配 act | 台账直读：strat=Σ notional_usd(state∈live,probe)；bot=Σ latest equity_snap.investment(launched)；earn=fin_holding.amount(earn_flexible，非稳定币→NaN 不实配折算) | 源缺→act=NaN 如实缺（不虚构 0——NaN 段照出） |
| venues | strat=fin_strategy.venue distinct；bot/earn=key 前缀 venue | 空→venue 级豁免 insuff 注 ven_miss |

枚举=`evlSubjects` 同口径三源并集（strat/bot/earn——禁第二套）；
枚举读败→insuff=enum（本帧无主体可算——同 evl_accept 读败径）。
帧龄超 `frame_stale_hours`→insuff=inputs_stale（照常算照常落——
输入陈旧是事实不是静默理由）。

## 3. 输出契约（ops_event 量表 ticket='alloc_shadow'）

```
v=<fp> nav=<usd> sh=<Σ> act=<Σ> d=<Σ> over=<n> under=<n> \
  | fam=<key> lvl=<n> tr=<tier> sh=<usd> act=<usd> d=<usd> \
    bnd=<csv|-> ven=<csv> clu=<cluster|->[,over][,under][,eq] \
  | insuff=<csv>
```

- 族段按 |d| 降序（超配/欠配榜天然排序）；d>0=欠配（应配>实配）、
  d<0=超配（实配>应配）、|d|<1 USD→`eq`；act=nan→d=nan 无榜位词
  排榜尾（如实缺不虚构序位）。头注 `act=`/`d=` Σ 只纳非 NaN 行。
- `bnd`=实际生效压缩级 csv（cap/risk/clu/ven 序——应用序）；
  输入缺口词：lvl_miss/card_miss/ven_miss 不入 bnd 入 insuff。
- 指纹=全族 sh/act/lvl/bnd 摘要——gaugeDue 同纹抑闸（实配变=
  纹变自报）；beat 每拍必算，落不落由纹闸决（幂等防刷屏）。
- **禁线**：本件零 INSERT 配置/零 UPDATE 仓位/零 exec 调用——
  消费归裁定链（建议≠动作；Report 类结构无任何动作方法同 D1 律）。

## 4. 单调性/降级保证（验收锚）

- lvl↑→sh0↑（w 单调非降）；压缩级均为乘性 ≤1 因子→相对序保序。
- 集中度超限→pro-rata 压缩（cluster/venue 两级可叠加）。
- 全输入缺→insuff 词表齐+各族 sh=0 照落帧（机械落帧纪律——
  冻结态/断供态帧不缺席）。
