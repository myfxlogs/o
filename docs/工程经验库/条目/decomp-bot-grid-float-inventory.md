---
schema_version: 2
id: decomp-bot-grid-float-inventory
kind: pitfall
risk: low
status: verified
keywords: ["decomp_pos_fragment", "bot", "网格", "float_profit", "grid_profit", "存货减值", "归因入账"]
scope: [升件处置, 分解件, okxgrid, fin_bot_equity_snap]
summary: bot面 decomp_pos_fragment（grid_profit单调正∧float_profit负吞噬）的判词分层：现货网格的float件=工作存货浮亏非异腿残损——下跌趋势中买跌积存减值=设计内敞口，判词=归因入账非病灶；先核investment规模+net占本金比，真病灶（拉起败/平仓败）另票接管，勿把存货浮亏裁成结构缺陷。
first_seen: 2026-11-28
last_verified: 2026-11-28
skills: []
evidence_refs:
  - type: server_fact
    ref: 升件#44535/#45748 bot#1（okxgrid BTC-USDT现货网格）——investment=$100，grid_profit=+1.013单调正增（24h+0.034），float_profit=-2.325恶化（BTC下行存货减值），吞噬比2.29超阈1.50；net=-$1.31（-1.3%）；判加拉起败×14（OKX 51000）另票#45760接管
  - type: code
    ref: ProbeDecompWatch bot面判据=grid单调非降正增∧float末值<0∧|float|>grid×drag_ratio（internal/portfolio/hunger/decomp.go:121-176）；playbook-esc.md decomp_pos_fragment 弹目（处置三择：拆仓改腿/数据面伪象销/阈值误报销）
  - type: lesson
    ref: fin_eng_lesson#117 signature=升件:decomp_pos_fragment:bot:1（canon 化裁定 2026-11-28）
---

# bot 面分解件：现货网格 float 负件=工作存货减值——判归因入账非腿缺陷

## 坑形

`decomp_pos_fragment` 探针 bot 面判据是机械面：`grid_profit` 单调正增
∧ `float_profit<0` ∧ 吞噬比超阈即火。对**现货网格 bot**（okxgrid 族），
这几乎是个恒成立式——下跌趋势中网格按设计买跌积存，存货浮亏随行情
加深，grid 利继续正增，吞噬比只增不降。探针每 ~24h 复火是诚实的，
但若每次唤知都重新做「拆仓/改腿/退役」的三择分析，纯烧会话税。

## 判词分层（处置径——写进处置行）

1. **先核 float 性质**：现货网格的 `float_profit` = 网格工作存货
   （quote 买 base 积存）的市价浮亏，**不是异腿残损**——对照 paper 面
   「租金件 vs 价差件」的真异腿吞噬，这是同一持仓的标记面。
   下跌趋势减值=设计内敞口（买跌卖弹的「跌」面），非结构缺陷。
2. **再核规模**：`fin_bot_equity_snap.investment` + net/grid 比。
   $100 实验仓 net -1.3% = 风险预算内波动；若 net 亏达本金数个点
   或存货持续单向膨胀（只买不卖=价出区间下缘），才升级结构判词。
3. **真病灶别埋**：float 吞噬不是病灶，但同窗的**判加拉起败/
   判平退不出**是——分两条线（存货判词 vs 拉起/平仓病灶票），
   勿用「吞噬=设计内」盖过拉起败簇。
4. **平衡账载行**：销词带可核数——grid 现速回抵 float 所需日数
   ∨价回区间自愈条件，下轮对拍用。

## 防点

- 探针判据本身无需改（事实账诚实）；判词模式归本条——同窗再火
  直接引 `canon:decomp-bot-grid-float-inventory` 判归因入账销，
  附当窗 investment/net 实读数。
- 升级线：investment 规模显著放大∨存货单向膨胀（24h 无卖单成交）
  ∨net 亏穿实验预算档——三任一=回结构判词走 playbook 三择。
