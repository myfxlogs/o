---
schema_version: 2
id: qtywatch-venue-ledger-reverse-enum
diff_kind: observation
kind: pattern
risk: low
status: verified
keywords: [币量守成, qtywatch, venue-ledger对拍, 反向枚举, "{ccy:qty}", 成本缺失币, 零成本币, O-70700, O-70660-Q4, fin_known_residual, qty豁免, escpost]
scope: [internal/research/qtywatch, cmd/research/dcd.go, cmd/core/venue_qty.go, internal/ledger/recon_acct.go, internal/ledger/residual_tracked.go, internal/ledger/diff_px.go]
mech: [盲区显形]
immune_layer: [观测面]
summary: O-70660 裁 Q4 件——venue→ledger 反向枚举观测臂：既有 recon 白名单（FundCcy/wl）是 ledger 驱动，venue 持仓而账本零足迹的币（空投/未建账/册外）结构性隐身；qtywatch 臂以 venue 全币种快照（okxQtyNAV 三分量+transit 同构）对账本 {ccy:qty} 向量（fin_cashflow+parked/dcdBase/nativeBase 同源 ReconSets）逐币对拍，数量差超阈/无价照报升件；成本缺失币（腿账 covered 不足）数量异动以本臂量表快照为基线告警——纯观测零闸，判据码零动
first_seen: 2026-12-08
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: ticket
    ref: O-70700
  - type: ticket
    ref: O-70660
---

# qtywatch 币量守成观测臂——venue→ledger 反向枚举补盲

## 病灶形

ledger recon（recon_acct.go）枚举面=wlSet 白名单（FundCcy 账户域键
∪组件归户键）——**ledger 驱动**：账本认为该看的币才看。venue 侧
实有持仓但账本零足迹的币（空投直入/未建账来源/册外转入）不在任何
白名单键→结构性隐身，永不对拍。O-70660 复审驳回链 Q4 裁定=另票
补此盲（守成核验选项 C 内核+成本缺失币监控同件）。

## 判据形（对拍面镜像 recon_acct.go:178-199 序）

- **venue 侧**=okxQtyNAV 同构五分量：交易户 cashBal+stgyEq（upl
  不入量域）+funding bal+savings amt+dcd live/settled 名义
  （settleCcy 已注册 funding/earn 者防双计剔除）+fin_transit_hold
  在途回加。任一分量读败=整拍让位（部分向量=假差成批）。
- **ledger 侧**=fin_cashflow venue='okx' 非 earn_in/out 全量+
  parked/dcdBase/nativeBase 三组件（ledger.ReconSets 单源调用——
  组件谓词漂移=对拍面同源消费禁第二副本）；mtm USD 浮盈不入币量
  域结构性不加（两侧天然同基零需镜像）。
- **豁免**=qty:<units> 币量豁免先扣币量空间（跨账户合计=宁宽勿漏
  方向多豁非漏报）；USD 豁免=静态行合计近似（trackedExempt
  resolver 机件不复制——漏计=容差偏小=多报向 fail-safe）。
- **判差**=priced 折 USD 对 research.qtywatch.diff_usd 阈（缺省
  $2）+静态 USD 豁免；无鲜价 fail-closed 照报不估（无价≠静默同
  diffOut 判例）；鲜度界 10min 同 diffPxMaxAge。
- **成本缺失币**=venueQty>eps 且腿账 covered 不足（costReplay=
  venue_qty.go spotCostBasis 忠实镜像——qty_base 权威/sz_unit
  消歧/未消歧跳腿禁猜）；异动基线=本臂 ops_event 量表快照
  {ccy:qty}（self_state/dcd_live 指纹同例零新表）；阈=priced
  折 USD>move_usd 或无价相对>move_rel；稳定币结构性排除（报价
  单位非零成本币语义件）。

## 接线与边界

- 宿点=cmd/research researchArms 长细胞（o-research 单元内臂——
  resident_units 不单列，同 oppsurface/gapscan 先例）；拍距热启
  research.qtywatch.interval_min 缺省 30min；enabled=0 显式退役闸。
- 升件=escpost.Insert 对账域唯一 Go 写径（scope=qtywatch_diff_
  okx_<ccy>/qtywatch_costmiss_okx_<ccy>，24h 去重窗）；量表快照
  seat='research/qtywatch'（量表=闸外词直通）。
- import 边=internal/research/qtywatch→internal/ledger（ReconSets
  同源消费）——check_import_direction 白名单已登，观测面读账不改账
  非钱径环入；钱径判据码零动（venue_qty.go/recon_acct.go 原样）。
- 已知近似（如实登记）：fin_transit_hold 无 venue 列=全 venue 在途
  合计（okx 拆账粒度本表不载——venue_qty.go 同谓词沿用）；qty 豁免
  venue 级折叠 vs recon account_id 精确扣；USD 豁免仅静态行（跟踪
  行归 recon 本体判读）。

## 消费角色授权验收边界（O-99998 补）

- **fin 池消费面=review_rw 最小 SELECT 五表**（fin_0394 canonical
  在案）：fin_account/fin_order_leg/fin_risk_decision/
  fin_known_residual/fin_transit_hold——ReconSets（FundCcy/
  AccountRows/ParkedAmt/DcdBaselineAmt/NativeBaselineAmt）+
  costReplay+ledgerQty+venueQty 分量⑤ 实读面；fin_position/
  fin_cashflow/ops_event/ops_event_act 既有权；app_config 属
  escpost EscGate fail-open 容忍读面**不授**（授予=全域激活
  复火冷却/日预算经济闸=越最小面）。新接 fin_* 表进臂=同迁移
  补 GRANT，禁手工补权。
- **heartbeat≠扫描成**：roster BeatLoop 只证进程活——拍败自报
  走 writefail.Report（esc_class='写败' scope=RESEARCH-TICK/
  qtywatch 24h 同 scope 去重，peer 臂同式）；验收扫描恢复以
  ops_event `seat='research/qtywatch' event='量表'
  ticket='qtywatch_okx'` 快照行为准，journal 无 permission
  denied 为辅证——「无成功行」先查拍败自报面再定性。
