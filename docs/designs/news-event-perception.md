# 新闻/事件历感知细胞 canonical——防御优先三件套一期（O-60840）

状态：施工定稿（2026-12-04——业主授权裁定席：不做速度 alpha；价值三层=防御>语境>慢错价，
本票只建前两层机械件，获利面量化归研究席求知票另立）。

## 0. 事实现状与裁定

- **关键认知（裁定在案）**：crypto 黑天鹅在行情数据里比新闻到得早（已有传感器）——
  新闻增量=**计划事件历**（提前已知零速度要求）+**监管慢燃**+**解释面**。
- **两件皆纯机械零 LLM**（纪律照 O-60830 分级契约）：信息档不占 ops_esc 待决队列；
  幂等纹+聚合一族一帧；单拍落件上限；读败 fail-closed；LLM 解读面本票禁建。

## 1. 挂载裁定（同拍距长细胞，非新 resident unit）

两探针皆挂 `cmd/core escLoop` 60s 拍新探胞（`eventCalCheck`/`newsGuardCheck`），
内部自节流（事件历 30min/新闻 10min）；纯检测逻辑归 `internal/research/{eventcal,newsguard}`
包（cmd/core 薄挂点同 mktstruct O-60730 例）。**非新 resident unit**——escLoop 探胞
不注册 resident_units 三册。

## 2. 事件历细胞（eventcal）

- **三源+一本地历**：
  - FF 周历 XML（`nfs.faireconomy.media/ff_calendar_thisweek.xml`——与 notify/calendar.go
    同钦定面）：Medium+ impact 入历（Low 噪音不入）；
  - FOMC 钦定静态表（federalreserve.gov fomccalendars 公示日程 Last Update 2026-11-18
    在案，决议声明日 14:00 ET；2026-01~2027-11 全谱含 30d+ horizon 补周历盲区）；
  - NYSE 休市规则历（元旦/MLK/华盛顿/受难日 computus/纪念日/Juneteenth/独立日/劳工/
    感恩/圣诞，周六日顺延观测规，年±1 窗零外源恒可算）；
  - OKX 股票代币名册（`instruments?instType=SPOT` instCategory=3 实拉）×Nasdaq 财报历
    API（前瞻 14d 日拉；pre-market→12:30Z/after-hours→21:00Z 锚）。
- **产出=信息档帧**：`probe_info` 专用表（src=`事件历` skey=`事件历/<kind>/<slug>/<pre|post>`，
  PK 幂等首写赢+60d 保留窗——O-60840 容量裁定，信息档不入 ops_event 事实账，
  永不占 ops_esc_pending 待决队列）；相位窗 pre=[T−24h,T)/post=[T,T+6h)（休市 post=30h），
  40d skey 对账重启零内存依赖，fireCap=40/拍；源各自 6h 刷新节距、败源保旧缓存让位
  （fail-closed 不发假行）。
- **消费面**：供网格/仓位面将来消费（本票只产事实帧不接消费端）。

## 3. 防御新闻探针（newsguard）

- **源清单钉死**（RSS 免费无 key——取证在案；新增源=改 feeds const+本档注）：
  coindesk arc outboundfeeds / cointelegraph / decrypt。
- **黑名单词表=核心质量账（误报率）**：只收黑天鹅级防御事件词——depeg/exploit/hack/
  halt·suspend·frozen·pause+trading·withdrawal·deposit·operation·transfer 对象窗/
  trading halt/delist/SEC charges·sues·action·investigation·subpoena·enforcement/
  ban+in·from·on·crypto·token/crypto ban/insolven·bankrupt/rug pull/funds drain·
  siphon·stolen/death spiral/protocol·exchange collapse·shutdown。**行情波动词一律不收**
  （crash/drop/selloff/rally 类市场波动非防御事件）。
- **分级落账**：命中→`escpost.Insert`（唯一 Go 升件径，票抑+窗内未销去重）
  class=`新闻黑天鹅` scope=`新闻黑天鹅/<族>` dedupWindow=24h——**聚合一族一帧**
  （族键=depeg/exploit/halt/delist/regulatory/collapse/other 首个命中族）；
  未命中→信息档 `probe_info`（src=`新闻` skey=`新闻/<feed>/<sha1(link)[:16]>`，
  PK 幂等首写赢+60d 保留窗），infoCap=30/拍。
- **幂等**：信息档 skey 30d DB 对账（probeinfo.Seen，重启零内存依赖）；黑天鹅族级
  24h 窗去重由 escpost.UndamagedExists 承（批内重复同被抑——同事务对账）。
- **节奏**：10min 自节流（新闻面分钟级新鲜度足够）；单源拉取/解包败 fail-closed
  该源让位下拍，不拖垮他源。

## 4. 验收判据（票面钦定）

- 回放锚：USDe 脱锚窗（2024-08-05 Ethena ~5% 脱锚同型标题）关键词滤出率——
  `TestUSDeDepegReplay` 三标题必出 depeg 族+同窗常态标题零误报；
- 常态周零误报升件：`TestFamilyOf` miss 谱七例（selloff/crash/rate pause/
  new listing/TVL growth/unlock/whale move）零命中断言；
- 事件历未来 30d 覆盖 FOMC≥1 件正确在册：fomcDates 2026-12-09 在册（声明日
  14:00 ET=18:00Z 锚）；
- check_all 绿戳；收口报 `[施工收口:O-60840] @ sha=<40>`。

## 5. 边界与留白

- LLM 解读面本票禁建——黑天鹅升件 note 只载事实要素（族/feed/标题/链接），
  语境解释归外席会话；
- 获利面（慢错价）量化归研究席求知票另立；
- Nasdaq 财报时点为 UTC 近似锚（ET 换算未做 DST 逐日校正——pre-market 锚
  12:30Z 在 EST 期偏 1h，事件窗 24h pre 宽容度内无实害）；
- 代币化股票名册=SPOT instCategory=3 实拉（与 instcensus O-60810 同供给面
  自包含直拉不 import data 层）。

## 6. 容量裁定（O-60840 bug 段——先裁定后修，2026-12-05 施工席）

**判据**（票面钦定）：常规信息档合计>500 rows/日 或存在无聚合无冷却逐条
ops_event 写入=不合格必修；黑天鹅级升件路径不得受损。

**实测取证**（2026-12-05 直拉）：OKX instCategory=3 名册=238 tickers；
FF 本周历 106 events 中 Medium+=25；RSS 窗 cointelegraph=30 items /
decrypt=38 items / coindesk 本环境 429（Vercel checkpoint——fail-closed
让位设计内，源可用性不影响容量判）。

**逐源写入点 rows/day 上界**：

| 探针 | 写入点 | 落点 | 幂等/聚合机制 | 理论 rows/day 上界 | 裁定 |
|---|---|---|---|---|---|
| newsguard | 黑天鹅升件 | ops_event `升件`（escpost.Insert） | 族键 24h 窗去重+票抑 | ≤7族×1/24h=**7**（实际~0-3） | 合格——稀有事件天然有界 |
| newsguard | 信息档 | ~~ops_event `信号` 行~~ → **probe_info** | skey=新闻/<feed>/<sha1[:16]> PK幂等 | 修前 infoCap30×144拍=**4320 硬顶**（有效=三源新发文率~65-200） | **不合格必修→已修** |
| eventcal | 信息档 | ~~ops_event `信号` 行~~ → **probe_info** | skey=事件历/<kind>/<slug>/<相位> PK幂等+40d对账 | fireCap40×48拍=1920 硬顶不可达——受历源事件数约束：FF Medium+~25/周、FOMC 8/年、休市~10/年、财报=名册238∩Nasdaq14d前瞻（全市场单日财报≤~100、名册占比~10-25%→≤~25/日）→ 峰值~60-80、典型~15-30 | 原径<500 亦合格；统一归专用表——「信息档不入事实账」单律 |

**修法=候选①信息档改专用表**：`probe_info`（fin_0327——PK(src,skey)
首写赢 DO NOTHING+60d 保留窗 probeinfo.Prune 每拍顺手清；60d>各探
dedup 窗 30/40d）。裁定后 **ops_event 信息档写入=0 行/日**，
probe_info 信息档写入=新发文/事件数（newsguard ~65-200/日典型、
eventcal ~15-50/日典型），保留窗界内总量 ~60d×~250≈1.5 万行
（~5MB 级——有界）。黑天鹅升件 ops_event 路径零改动。
