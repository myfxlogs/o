# venue 键语义 canonical（O-60740）

- id: venue-semantics-canonical
- date: 2026-12-03
- status: 设计档（本票交付面=设计档+取证账；schema/码面/迁移施工归触发窗另票）
- owner_anchors: 业主令 2026-12-03④（碎片化实证）+⑥（新 CFD 户 1-2 季度内接入）
- evidence_asof: 2026-12-03，生产实读 :5544 db=o（FIN_PG_DSN=roster_rw / FIN_PG_RO_DSN=o_fin_ro 双角色并集）+ :5433 冻结旧库

## 0. 判词摘要（机读三答）

```yaml
q1_target_semantics:
  pick: "方案A——venue 键具名归一：值域收敛 = fin_venue_roster.venue（账户一等公民）"
  rejected:
    - "方案B roster 别名层：平台标签→多账户不可归一（'mt5' 同时映 xmglobal+exness 历史），别名层结构性无解"
    - "方案C 独立 broker 列：venue(域标签)+broker_account(账户)双键并存=新碎片面，账户维不first-class反而降级"
  invariant: "venue 列取值 ∈ fin_venue_roster.venue ∪ 登记白名单（ledger 簿记域等）；平台域/对域/信号源域查询走 roster proto 枚举或专用列，禁塞 venue 列"
  organic_evidence: "fin_order_leg 已自发完成归一——CFD 腿 venue 由 'mt5'(止11-25)→'exness'(11-26~27)→'xmglobal'(11-28起当前)，证明具名归一可行且已是事实方向"

q2_migration_path:
  scale: "非名册 venue 值 ~910 行分布 9 表（'mt5'255+'mt5xokx'52+'tron'427+'sim'108+'cmc'7+'gmx'1+'okx:*'2+condition_gap 候选域56待裁）+6 表授权盲区待补 census"
  mode: "分两层：账户域误用（mt5/mt5xokx）机械回填单事务；域标签误用（tron/sim/cmc/gmx/okx:*）逐域裁定迁出 venue 列；writer 同票修；回滚=pre-image 表"
  acceptance: "归一验收锚 = census SQL 返零非名册值（白名单除外）∧ check_hardcode 扩 venue 字面量断言 ∧ fin_order_leg 先例对拍"

q3_trigger_window:
  primary: "新 proto='cfd' roster 行 state→'active'（condreq 供物径登记后、collect/execute 授权前）必须先过本档归一验收"
  early_fire: "任一 venue 键面日增非名册值 >0（fin_strategy 'mt5' 12-03 仍增13行）→ 提前触发，不等新 broker"
  pre_trigger_discipline: "即日起新写 venue 值必须 ∈ roster.venue∪白名单；平台域问题用 proto='cfd' 枚举解"
```

## 1. 取证账（生产实读）

### 1.0 双库拓扑 + 授权面勘正（前提）

| 实例 | DSN | 库 | 状态 |
|---|---|---|---|
| :5544 | FIN_PG_DSN(roster_rw) / FIN_PG_RO_DSN(o_fin_ro) | o | **活库**（纪元3 appliance，ops_event 59,267 行至 2026-12-03）——本档全部实证源 |
| :5433 | META_PG_DSN | o | **冻结旧库**（纪元2 尾声，ops_event 止于 2026-11-11）——迁移成本≈0 |

**授权面勘正（取证第一课）**：`information_schema` 只见当前角色有权表——roster_rw 视图 ~30 表、o_fin_ro ~50 表。**6 张 venue 相关表在 :5544 存在但双角色均无读权**（permission denied 实证存在性）：`md_ticks`、`fin_account`、`fin_symbol_dialect`、`fin_venue_untradeable`、`fin_venue_position`、`md_account_events`——其 venue 键面 census 归触发窗票以有权角色补（列入 §2.2 step_1）。spec 点名的 `fin_position` 活库**存在**（216 行）但**无 venue 列**；活库执行/仓位面=`fin_execution`（无 venue 列，经 strategy_ref/token_id 间接归属）+`fin_order_leg`（**有 venue 列**，腿级键）。

### 1.1 名册真源（fin_venue_roster 实读，:5544）

账户注册表，`venue` 列=**账户级身份 token**（internal/mt5/roster.go:20-35：「venue token 一身三任=数据面 venue 键+执行路由键+凭据键前缀」；`SessionKey()=<venue>.session_token`，`SymbolsKey()=<cred_ns>.symbols`）。

| venue | proto | login | state | alias | platform | 角色 |
|---|---|---|---|---|---|---|
| okx | cex | — | active | OKX | — | collect,execute |
| okx_read | cex | — | active | OKX只读 | — | collect |
| xmglobal | cfd | 110660304 | active | XM | mt5 | collect,execute |
| exness | cfd | 3838298 | **disabled**（2026-11-27 业主令暂退役） | Exness | mt5 | collect,execute |
| hyperliquid | dex | — | registered | Hyperliquid | — | — |
| binance | cex | — | active | — | — | collect |
| ibkr_paper | cex | — | registered | IBKR纸盘 | — | — |

时间线：7 行全建于 2026-11-24；exness 2026-11-27 disabled；xmglobal 全程 active。**名册值域=归一后 venue 列合法取值集**。

### 1.2 面×键全枚举（活库 :5544，双角色可读面全谱）

venue 列分布（行数=该 venue 值行数；窗口=min→max）：

| 表.venue | 键值分布 | 非名册值行数 | 窗口 | 语义实考 |
|---|---|---|---|---|
| fin_strategy | okx 3039 / **mt5 133** / exness 68 / **mt5xokx 52** | **185** | 10-24→12-03 | 'mt5'=平台泛称不记账户（inst 方言 #×75/m×37/bare×21 混载）；'exness'=账户名——**同模板族 mt5_dir_mom 下两拼法并存=业主令④铁证**；'mt5xokx'=跨所对域标签（simdrill xvenue-carry 细胞，inst 全 BTC-USDT-SWAP） |
| fin_order_leg | okx 558 / **mt5 72** / xmglobal 66 / exness 20 | **72** | 10-24→12-03 | **腿级 venue 已自发归一**：'mt5' 腿止于 11-25→'exness' 11-26~27→'xmglobal' 11-28 起当前——具名账户键已是事实方向，残留 'mt5' 为迁移前存量 |
| fin_ledger_snapshot | okx 132 / **mt5 34** / **tron 25** / exness 9 / xmglobal 9 / binance 8 | **59** | 10-24→12-03 | 'mt5' 存量止 11-25；'tron'=链域标签非 venue；exness/xmglobal 双账户并存正确形 |
| fin_cashflow | okx 12,324 / **tron 402** / **sim 108** / binance 30 / exness 4 / xmglobal 3 | **510** | 10-24→12-03 | 'tron'/'sim'=资金流域标签（链上/模拟）误用 venue 列；'okx' 未分资金户/交易户（O-39440 子户维教训同面） |
| fin_opp_template | okx 18 / binance 2 / exness 1 / xmglobal 1 / **cmc 1** / **mt5 1** | **2** | — | 'cmc'=数据源标签；'mt5' 存量 |
| fin_opp_hypothesis | okx 29 / **mt5 2** / **cmc 1** / **gmx 1** | **4** | 10-28→11-18 | 'cmc'/'gmx'=信号源/协议标签漏入 venue 列 |
| fin_capability_surface | okx 23 / **mt5 13** / **cmc 5** | **18** | — | 能力面 venue 列混平台泛称+数据源标签 |
| fin_known_residual | okx 63 / xmglobal 2 / **okx:earn 1** / exness 1 / **okx:trading 1** | **2** | — | **复合子账户键** `venue:sub` 形（O-39440 子户维教训的另一变体） |
| fin_condition_gap | okx 6 + **候选域** mexc/dydx-v4/bitget/gate/kucoin-futures/binance-usdm/bybit 各 8 | 56 待裁 | — | 用 fin_venue_candidate 命名空间值——域外键，是否纳入归一待触发窗裁定 |
| fin_pnl_bucket / fin_pnl_net | okx 872+333 / xmglobal 1 | 0 | — | 基本 canonical |
| fin_position_view（视图） | 空 216 / okx 2 | — | — | venue 多空混载，视图层需复核口径 |
| fin_holding / fin_bot_order / fin_transit_intent | okx only | 0 | — | canonical |
| fin_venue_candidate | 14 候选名（含 **mt5/xmglobal/exness 三键并存**） | — | — | 候选登记独立命名空间——自身即碎片实证；不并轨（§3） |
| md_klines / md_funding | okx only（74,665 / 43,049 行） | 0 | 08-06→ | canonical |
| md_equity_curve | okx 7,622,741 / **ledger** 2,112 | 白名单 | — | 'ledger'=簿记域标签，登记白名单例外 |
| ops_event venue 词面 | note 自由文本 14d top：okx 2030/mt5 363/bybit 354/tron 144/hyperliquid 117/exness 82/cmc 69/mt5xokx 51/mexc 20/gate 19/xmglobal 19/binance-usdm 18/kucoin-futures 15/okx_read 13 | — | — | append-only 事实账，**冻结不动**（§3） |
| 授权盲区 6 表 | md_ticks/fin_account/fin_symbol_dialect/fin_venue_untradeable/fin_venue_position/md_account_events | ? | ? | 存在但无读权——census 归触发窗票补 |

**碎片化全景**：venue 列实际 承载四类语义——①账户身份（okx/xmglobal/exness，规范目标态）②平台泛称（'mt5'，账户不可知）③对域/链域/源域标签（'mt5xokx'/'tron'/'sim'/'cmc'/'gmx'，根本不是 venue）④复合键（'okx:earn'/'okx:trading'）。`fin_order_leg` 时间线证明 ②→① 的迁移已在腿级自发发生（mt5 键 11-25 后零新增），而 `fin_strategy` 的 'mt5' 写入 **12-03 当日仍增 13 行**——同一语义在不同表新旧写点并存，碎片仍在加深。

### 1.3 venue 键读写点全谱

- **名册读面**：38 个 Go 文件引用 `fin_venue_roster`；23 个文件消费 `mt5.ActiveCfdVenue / VenueAccounts / IsCfdProtoVenue`（internal/mt5/roster.go:40-45 活跃户枚举 `state NOT IN ('disabled','removed')`；`ActiveCfdVenue`=proto='cfd'∧active ORDER BY venue **LIMIT 1**——多活 CFD 户时静默择一，触发窗票必须复核改显式账户参数，见 §3-7）。
- **venue 字面量硬编码**：`'mt5'`/`'exness'` 字面量散见 ~102 个非测试文件（Go+scripts；O-41383 已普查 13+ 文件根修一轮，`check_hardcode.sh` 四面断言在 check_all 在案——本档扩其 venue 面）。
- **写点**：`fin_strategy.venue` 由 lifecycle 开户径（xvenuepair.go:78 副腿行硬编 `'mt5'`）+ research persist（dirmom/gridcfd/regime Runner.venue 参数化）+ simdrill 细胞（venue=pair 常量 `VenuePairXvenue='mt5xokx'`，internal/platform/excell/excell.go:12-31）写入；`fin_order_leg.venue` 腿级写点已产出 'xmglobal' 规范值；`fin_cashflow.venue` 由资金流径写 'tron'/'sim' 域标签；`ops_event` venue 词面=席位自由文本约定 `venue=<key>`。
- **平台域消费先例**（归一后走 proto 枚举）：`xvenueswap.go:25` `s.venue IN (SELECT venue FROM fin_venue_roster WHERE proto='cfd')`（O-37449/O-41383 已落地形）；`depenum_mt5venue.go` proto='cfd' 全列枚举；`allocin_dims.go:108` CFD 集字面量 `{mt5,mt5xokx,cmc}` 硬编（归一窗须改名册枚举）。

### 1.4 xm/exness 符号方言差异对键面影响

| 方言 | 后缀 | 实证分布 | 键面影响 |
|---|---|---|---|
| XM（xmglobal） | `#`（75 行）+ `m`（混载）+ bare | venue='mt5' 桶内 | `#`/`m` 后缀**不构成账户判据**——m 后缀 XM/Exness 两户共用（exness m×67+bare×1；mt5 桶内亦有 37 行 m） |
| Exness | `m` | venue='exness' m×67+bare×1 | 账户判别只能靠 venue 值本身——值错=账户归属全错 |
| OKX | `-SWAP`/`-USDT` 等 | venue='okx' | 规范形 |

方言映射仓 `fin_symbol_dialect`（粒度=(venue,account)，internal/mt5/dialect.go:1-11「映射=确认件非推断件」）**在 :5544 存在但无读权**（授权盲区）——'mt5' 桶内 m 后缀行的账户归属**当前结构性不可考**（fin_strategy 无 account 列），归一时按时间窗+业主断言「mt5=XM 泛称遗留」归 xmglobal；歧义窗（11-25→11-27，exness 未 disabled 前）61 行列入人工抽核清单，fin_order_leg 的 'mt5'→'xmglobal' 自发迁移先例作旁证。

### 1.5 历史包袱量化（迁移成本）

**第一层·账户域误用（机械回填，值域可判）**：

| 对象 | 行数 | 迁移动作 |
|---|---|---|
| 'mt5' 全部 venue 列 | fin_strategy 133 + fin_order_leg 72 + fin_ledger_snapshot 34 + fin_capability_surface 13 + fin_opp_template 1 + fin_opp_hypothesis 2 = **255** | →'xmglobal'（歧义窗抽核；fin_order_leg 存量同法） |
| 'mt5xokx' | fin_strategy 52 | →'okx'（对域身份由 template_ref `xvenue-carry@mt5xokx` 承载） |
| 'okx:earn'/'okx:trading' | fin_known_residual 2 | 拆分=venue 'okx'+子账户语义归位（O-39440 口径） |

**第二层·域标签误用（逐域裁定，非机械改名）**：

| 对象 | 行数 | 裁定方向 |
|---|---|---|
| 'tron' | fin_cashflow 402 + fin_ledger_snapshot 25 = **427** | 链域标签——迁出 venue 列（专用列/前缀约定），归属账户另裁 |
| 'sim' | fin_cashflow 108 | 模拟域标签——同上 |
| 'cmc'/'gmx' | capability_surface 5 + opp_template 1 + opp_hypothesis 1 = **7** | 数据源/协议标签——迁 evidence/meta 或裁定最近名册值 |
| fin_condition_gap 候选域值 | 56 | 候选命名空间是否纳入归一——触发窗裁定（§3-3 关联） |

**不动面**：ops_event 词面（append-only）、冻结旧库 :5433（~1,790 行 venue 键面随档封存）、md_klines/md_funding/md_equity_curve okx 行、fin_venue_candidate 命名空间、授权盲区 6 表（census 后并案）。

**结论**：数据面迁移 ~910 行 UPDATE/裁定量级——仍属小手术；真正成本在**域标签误用的语义裁定**（tron/sim/cmc/gmx 该去哪里）与**码面写点归一**（~102 文件字面量+读点谓词）及**多 CFD 户并存时的账户判别规则**确立。

## 2. 三题机读答案

### 2.1 目标语义选型

**裁定：方案A——venue 键具名归一，值域=fin_venue_roster.venue。**

机读不变量（验收可机检）：

```sql
-- I1: venue 列值域封闭（每个 venue 列各跑一次；白名单登记在册）
SELECT venue, count(*) FROM fin_strategy
 GROUP BY 1 HAVING venue NOT IN (SELECT venue FROM fin_venue_roster);
-- 期望：除白名单（md_equity_curve.'ledger' 等登记项）外全空
-- 同式适用于 fin_order_leg/fin_ledger_snapshot/fin_cashflow/fin_opp_*/
-- fin_capability_surface/fin_known_residual/fin_condition_gap(裁定后)
```

```sql
-- I2: 域标签出列——venue 列只承载账户身份；
-- 平台域=roster proto='cfd' 枚举；对域=template_ref/hypothesis_ref；
-- 链域/源域/模拟域=专用列或 meta（触发窗票逐域落位）
```

```sql
-- I3: 新写守卫（early_fire 机检）
SELECT count(*) FROM fin_strategy s
 WHERE s.created_at::date = current_date
   AND s.venue NOT IN (SELECT venue FROM fin_venue_roster);
-- >0 = 当日仍有非名册键新写 → 提前触发归一施工
```

三案对比（成本/风险）：

| 方案 | 数据迁移 | 码面改动 | 账户一等性 | 风险 |
|---|---|---|---|---|
| **A 具名归一（选）** | ~880 行（机械 307+裁定 ~570） | 写点改名册值/枚举；'mt5' 平台域读点改 proto='cfd' 枚举（先例在案） | venue=账户身份，天然一等 | 'mt5' 桶 61 行歧义窗→抽核；域标签迁出列需逐域裁定落点；多 CFD 户并存时 writer 必须显式取账户（fail-closed 不猜） |
| B roster 别名层 | 0 | 全部消费点加别名解析 join | **不达标**——'mt5' 平台标签对应多账户，别名层无法一对多归一 | 结构性无解，弃 |
| C 独立 broker 列 | 新列+回填+双写过渡 | 全消费点须选键=新碎片面 | 达标但引入第二账户键 | 双键并存期语义分裂风险高于收益；roster.venue 已是账户 SSOT 再立列=重复真源，弃 |

方案A 与既有 canon 同向：`hardcode-venue-literal-roster-truth`（O-41383：名册=唯一真源、字面量=漂移病灶）、`venue-bucket-collapses-account-dim`（O-39440：账户维必须一等公民）、`venue-namespaced-key-vs-bare-sym-consumer`（O-49278：键域命名空间须单源解析）。**自发归一实证**：fin_order_leg 腿级 venue 已由 'mt5'→'exness'→'xmglobal' 自然演化至名册值——本档=把已发生的事实方向升格为全键面不变量。spec 引用的 `venue-analysis-roster-first` 条目经全仓核查**不存在**（rg 零命中，可能为拟建名/外部引用）——本档与上述实存 canon 对拍等效覆盖。

### 2.2 迁移路径

```yaml
phase_0_now:
  - 本档落地=规范宣告；即日起新写 venue 值必须 ∈ roster.venue∪登记白名单（纪律兜底，不等触发窗）
  - 'mt5'/'mt5xokx' 字面量对新写点即禁（check_hardcode 扩面归触发窗票执行）
  - fin_strategy 'mt5' 写点仍日增——early_fire 谓词 I3 落地后自动构成提前触发证据

phase_1_trigger_ticket:  # 触发窗施工票执行
  step_0_blind_census:
    - 授权盲区 6 表（md_ticks/fin_account/fin_symbol_dialect/fin_venue_untradeable/
      fin_venue_position/md_account_events）以有权角色补 venue census，并案本档 §1.2
  step_1_preflight:
    - census SQL（§1.5）重跑，非名册键清单落票面
    - 歧义窗清单：fin_strategy venue='mt5' AND created_at BETWEEN '2026-11-25' AND '2026-11-27'
      （~61 行）→ 方言+时间窗证据排序，人工裁定默认 'xmglobal'；fin_order_leg 'mt5'
      72 行同法（其自发迁移先例可对拍）
    - 域标签逐域裁定单：tron/sim/cmc/gmx/okx:*/condition_gap 候选域——每域落点
      （专用列/meta/名册值）逐行注记后方可动手
  step_2_backfill:  # 单事务（机械层）
    - UPDATE ... SET venue='xmglobal' WHERE venue='mt5'（fin_strategy 133+order_leg 72+
      ledger_snapshot 34+capability_surface 13+opp_template 1+opp_hypothesis 2=255，
      step_1 翻案者除外逐行注记）
    - UPDATE fin_strategy SET venue='okx' WHERE venue='mt5xokx'（52）
    - fin_known_residual 'okx:*' 2 行拆分归位
    - 域标签层按裁定单执行（非机械 UPDATE——迁列/迁字段/迁值逐域不同）
    - pre-image：CREATE TABLE _venue_semantics_bak_60740_<表名后缀> AS SELECT ...  -- 回滚件
  step_3_writer_fix:  # 同票码面
    - xvenuepair.go:78 副腿行 'mt5' → 显式账户参数（ActiveCfdVenue 仅单户场景合法；
      多活 CFD 户→fail-closed 升件禁 LIMIT 1 静默择一）
    - allocin_dims.go:108 CFD 集字面量 {mt5,mt5xokx,cmc} → proto='cfd' 名册枚举
    - simdrill venuepair 常量 'mt5xokx' → pair 域与 venue 列解耦复核
    - dirmom/gridcfd/regime Runner.venue 参数源 → 名册值
    - fin_cashflow 'tron'/'sim' 写点 → 域标签迁出 venue 列（裁定单落点）
  step_4_acceptance:  # 验收锚（机读）
    - A1 census 返零：I1 全 venue 列（白名单除外）
    - A2 check_all 绿 + check_hardcode venue 面扩断言绿
    - A3 抽核：归一后 venue='xmglobal' 行数=迁移前 'mt5' 桶总数（翻案者除外逐行注记可对账）
    - A4 授权盲区 6 表 census 并案完成
    - A5 ops_event 落「venue 归一验收」行（event 词按现行 vocab 选定），含前后 census 对照
  rollback: "pre-image 表整表回写（~910 行量级秒级）；writer 修复可独立 revert；域标签裁定单留档可回退"
```

双写过渡**不需要**：体量 ~910 行，单事务回填与 writer 修复同票落地即原子切换；ops_event/冻结旧库/候选登记处全程不动。

### 2.3 触发窗定义（机读可判）

```yaml
insert_point: "condreq 供物径——新 CFD broker 凭据供物后、fin_venue_roster 行
  state='registered'→'active' 且 roles 含 collect/execute 之前；
  归一验收戳（A1-A5 ops_event 行）为激活前置件"

machine_predicates:
  P1_cfd_activation_gate: |
    -- 有任一 proto='cfd' 户在归一验收落账后被置 active/补 collect|execute 角色，
    -- 且无对应验收戳 → 阻断（condreq 路径人工闸+本谓词复核）
    SELECT venue,state,roles,updated_at FROM fin_venue_roster
     WHERE proto='cfd' AND state='active'
    -- 对照：ops_event「venue 归一验收」行 ts 与各户 updated_at 人工/脚本对拍
  P2_noncanonical_write_stop: "= §2.1 I3（当日非名册 venue 新写计数 >0 → early_fire）"
  P3_census_zero: "= §2.1 I1 全 venue 列返零（归一完成态判据）"

discipline_until_trigger:
  - 新写 venue 值必须 ∈ roster.venue∪登记白名单（可机检=P2/I3）
  - 平台域/全 CFD 宇宙查询用 proto='cfd' 名册枚举，禁 'mt5' 字面量
  - 域标签（链/源/模拟/对域）禁再写 venue 列——写点先裁定落点
  - canon 引用：hardcode-venue-literal-roster-truth（名册=SSOT）+
    venue-bucket-collapses-account-dim（账户维一等）+ 本档 §2.1
```

**early_fire 实证依据**：`fin_strategy` venue='mt5' 桶 2026-12-03 当日新增 13 行、12-02 新增 6 行——非规范键仍在日增；对照 `fin_order_leg` 'mt5' 键 11-25 后零新增——**写点间纪律不一致本身就是病灶实证**，归一施工不应空等新 broker 接入窗。

## 3. 不做清单（永不做）

1. **永不回改历史 ops_event venue 词面**——append-only 事实账，note 自由文本是历史陈述非键值，回填=篡改史证。
2. **永不动冻结旧库 :5433 任何行**——纪元2 档案，venue 键面随档封存。
3. **永不动 fin_venue_candidate 命名空间**——候选登记（binance-usdm/bitget/...含 mt5/xmglobal/exness 三键）是独立语义域，归一不并轨；候选→名册晋级时的键映射属晋级径另票。fin_condition_gap 用候选值一事=域归属裁定项（§1.5 第二层），非本条豁免对象。
4. **永不动 md_klines/md_funding/md_equity_curve 既有 okx 行**——已 canonical；`venue='ledger'` 为簿记域白名单例外永久保留。
5. **本票永不动 schema/迁移/码面**（spec ban）——§2.2 全部施工归触发窗票。
6. **永不保留 'mt5xokx'/'mt5' 为 venue 兼容位**——归一后无双写别名层；对域身份唯一载体=template_ref/hypothesis_ref。
7. **永不让 writer 猜账户**——多活 CFD 户并存时 venue 取值 fail-closed 升件，禁 `ActiveCfdVenue LIMIT 1` 式静默择一（roster.go 现行 LIMIT 1 语义在触发窗票必须复核改显式账户参数）。
8. **永不把域标签硬塞进名册值**——'tron'/'sim'/'cmc'/'gmx' 等非账户语义不为归一之名伪装成 venue；它们的归宿=专用列/meta/白名单登记，逐域裁定不机械改名。

## 4. canon 对拍

| canon | 对拍结论 |
|---|---|
| `hardcode-venue-literal-roster-truth`（O-41383） | 同向：名册=真源、字面量=病灶。本档把「venue 值域∈名册」升级为机读不变量 I1，并把 ~102 文件字面量面纳入触发窗改造谱 |
| `venue-bucket-collapses-account-dim`（O-39440） | 本档=该教训在 venue 键列的延伸实证：'mt5' 泛称桶=账户维被平台标签吞掉；fin_strategy 无 account 列=账户归属结构性缺失；'okx:earn'/'okx:trading' 复合键=子账户维另一变体；方案A 以 venue=账户身份补齐 |
| `venue-namespaced-key-vs-bare-sym-consumer`（O-49278） | 键域命名空间教训同族——本档归一后 venue 值域封闭，消费端不再需裸键/全键双形解析（SwapKeyOK 径不受影响） |
| `swap-snapshot-venuekey-mismatch` | venueKey 复合形（ic:mt5）与本档单键归一正交——复合键内部段仍须 ∈ roster.venue，归一后自动受益 |
| fin_order_leg 自发迁移先例 | 'mt5'→'exness'→'xmglobal' 时间线（§1.2）=方案A 已在腿级发生的事实证据，本档将其升格为全键面不变量 |
| mt-accounts skill / fin_venue_roster schema | roster.venue=账户身份 token、cred_ns=凭据键前缀、proto=平台类目三列语义本档直接沿用；platform 列（mt5）=传输协议非 venue 值域 |
| spec 引 `venue-analysis-roster-first` | **全仓不存在**（rg 零命中）——按实存 canon 等效对拍处理，已在 §2.1 注明 |

## 5. 复审抽核点（验收席用）

- 抽核1：`fin_strategy` venue='mt5' 抽 3 行 → inst_id 应为 MT5 方言（#/m/bare），created_at 分布与 §1.2 一致
- 抽核2：`fin_venue_roster` 7 行 venue 集合 = {okx,okx_read,xmglobal,exness,hyperliquid,binance,ibkr_paper}，exness state=disabled、updated_at=2026-11-27
- 抽核3：`fin_order_leg` venue 时间线——'mt5' max(ts)=2026-11-25、'xmglobal' min(ts)=2026-11-28（自发归一先例）
- 抽核4：md_klines venue 仅 'okx'（74,665 行）；fin_cashflow 'tron' 402/'sim' 108 行数复核
- 抽核5：授权盲区抽查——以有权角色 `SELECT count(*) FROM md_ticks` 应返回权限错误（证明存在性+无读权声明属实）
- 抽核6：fin_venue_candidate 14 行含 mt5/xmglobal/exness 三键（§1.2 末行）
