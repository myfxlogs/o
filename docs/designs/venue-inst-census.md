# venue 新品普查细胞 canonical（O-60810）

> 探针契约正本。实现=`internal/research/instcensus/`（纯感知零交易径）；
> 挂点=`cmd/core/instcensus_esc.go`+`feed_esc.go` escLoop 60s 同槽自节流；
> 供给件=`okxws.UniverseCatalog`（SWAP/SPOT FamSet+Category 同一供给件，
> 禁第二套 instruments 归一）；升件面=`escpost.Insert`→ops_event/ops_esc_pending。

## 1. 病灶与立意

名册盲实证（docs/designs/analog-organ.md mech# 族）：OKX 2026-07/08
上架权益类产品潮（live /public/instruments 实拍：instCategory=3 权益
245 SWAP+235 SPOT，含 XAAPL-USDT 2026-07-16、XIAOMI-USDT-SWAP
2026-08-12），系统侧 `fin_opp_eval` 对 AAPL-USDT-SWAP 已机械评 1222 次
——**覆盖≠认知**：数据面全量扫而无人识出「这是股票类」。venue 新品
比过去只有人工 `研究席:`/`求知:` 工单注入口（机检面缺席）。

本细胞=机械对拍补盲：venue 可交易 instrument 集 × 名册接触面 →
不在册=候选事件升件，资产类判别分层 valence，幂等纹防刷屏。

## 2. 语义钉死

- **普查面**：OKX live USDT 锷域 instrument 集——`UniverseCatalog`
  FamSet("SWAP")=live -USDT-SWAP ∪ FamSet("SPOT")=live -USDT，聚合到
  **base**（首 '-'/'_' 前缀）为产品单元。同 base 的 spot/swap/quote 变体
  合流一帧（BTC-USDT 与 BTC-USDT-SWAP=同一产品 BTC）。
  - 族界：SWAP/SPOT 两族（O 可交易 USDT 键域=采集面 wildcard 同集）；
    FUTURES 季度合约滚动与 OPTION 条款粒度=合约面非新品面不收
    （标的经 SWAP/SPOT 浮现）；USDC/他 quote 键域不入 USDT 面
    （族由 USDT 孪生覆盖，如 XAAPL-USDC 由 XAAPL-USDT 承载）。
- **名册/registry**：`fin_strategy(venue='okx') ∪ fin_position(未闭)
  ∪ fin_bot_order(launched)` 的 inst_id→base 集——**接触面**才算在册。
  fin_opp_eval/模板面机械全覆盖**不入册**（覆盖≠认知，名册盲语义本体）。
- **不在册=候选事件**：逐 base 判定，**O-69200 digest 化落件**——同拍
  同档帧合一类级升件（esc_scope='*' 聚合档，note=`vcen-digest` 载
  bases=/detail=/fps= 实例清单），替逐 base 升件（7d 实证 280 帧/
  pending 160 行=队列第一污染源）。
- **资产类判别**：venue `instCategory` 自判字段（实拍枚举：
  1=crypto 3=权益/代币化股票 4=商品）——3→`stock_token`、4→`commodity`、
  未识值→`cat_<n>`、1/缺席→`crypto`。优先级=新颖度降序（3>未识>4>1）。
- **valence 分层**：`knownClasses={crypto,commodity}`——类外一律新类
  升档（fail-safe 方向=宁可多唤不可漏新类）：
  - `venue_inst_newclass`（tier2，valence **55**——O-69200 再锚
    80→55：直送径=vcenclass 日闸按 esc_class 在场聚合唤起不读
    valence，80 的真实效果=pending MAXV 恒≥80 直唤不等龄复读机；
    55=噪底50上 MID60 下，pending 序可见、直送不受影响）=新资产类
    **研究席直送档**（dispatch_research.sh 第五触发 vcenclass 日闸键
    聚合唤起，同日多帧一唤，研究席按类聚合处置不逐 inst 烧会话）；
  - `venue_inst_new`（tier1，valence 40）=已知类常规新品事实帧。
- **幂等纹**：双轨——digest note `bases=` CSV 逐 base 补档+
  `fps=` 串载 per-base `fp=vcen:<venue>:<base>:t<tier>`；reported 档=
  ops_event esc_class∈两档 的最高 tier（①per-base esc_scope=
  `<venue>:<base>` 索引面 ②digest note bases= 串解析——升件+观测
  同收，经济闸降级观测行同样计已报）。同 base 同档或降档不续帧；
  **升档续帧**（reported<tier 现档）允许——如目录互证后类目翻新。
  读败=不落防刷屏（fail-closed）。
- **节流**：escLoop 60s 槽内 censusEvery=15min 自节流；单普查落件
  fireCap=40（tier 降序先落新资产类）——首跑名册盲存量分拍排水，
  稳态=只捕真新上市。
- **读败 fail-closed**：目录三拉/名册/reported 任一读败=本拍全让位，
  禁拿缺角数据产假阳性/假阴性。

## 3. 挂拍判据（器官增生）

同拍距（escLoop 60s 槽）+同宿点（cmd/core）+同数据面（PG+目录供件）
→长细胞不立 resident_units 新条（mktstruct O-60730 同例）；universe.go
Category 为供给件同源扩展非第二套归一。

## 4. 回放闸（验收钉死）

`instcensus_test.go` 夹具=8 月窗实证锚（live instruments listTime：
XAAPL-USDT 2026-07-16、XIAOMI-USDT-SWAP 2026-08-12）：
- **阳性**：名册盲 XAAPL/AAPL（cat=3）必出 t2 stock_token 帧，
  NEWCOIN（cat=1）出 t1 crypto 帧，在册面零帧；
- **幂等**：reported 档齐=零帧（现状窗零重复）；
- **横盘**：名册全覆盖=零帧；
- **升档续帧**：reported t1→现 t2 续帧，同档不续。

## 5. 已知界

- USDT 键域外品类（USDC 现货、币本位 SWAP、期权/期货合约粒度）不入面
  ——族级盲由 USDT 孪生/标的面兜底；venue 扩键域时供给件 FamSet 扩族
  即可，本细胞无感。
- 名册=接触面非「评估过」——eval 全覆盖品种首次接触（策略/持仓/网格）
  前仍视作名册盲会出帧一次，属设计语义非误报。
- research_audit.sh 四触发审计面未含 vcenclass（shadow 度量后续票）。
- tier1 `venue_inst_new` 帧消费面=O-70890 机筛环（`scripts/venue_screen.py`，
  o-vcscreen.timer 6h）——OKX ticker 实测 volCcy24h/range24h：下架/零成交/
  锚定(range<1%)/流动性不足(<$100k) 处置销账(研究席·源普查径)，survivor
  留 pending=机筛后净面+机筛注费算草稿+研究席 desk 票投递(在队不重复)。
  判据 env 可调；本普查面只产帧不判读，判读归机筛/研究席分层。

