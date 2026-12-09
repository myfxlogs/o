---
schema_version: 2
id: source-row-key-before-projection-blackhole
kind: pitfall
risk: critical
status: verified
keywords: [幂等键, 黑洞, fin_venue_bill, fin_cashflow, 投影, ON CONFLICT, 重放, 同事务, advisory lock, billrecon]
scope: [internal/ledger/funding, 一切「源行+投影行」双表写径]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 源行先独立提交占幂等键、投影后写不在同事务——投影写败后重放被 ON CONFLICT 零行吃掉=永久黑洞；修法=投影腿组单源行事务化+冲突径查子行重投影+advisory lock 锁内复检防并发双计
first_seen: 2026-12-08
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: ticket
    ref: O-70850
  - type: doc
    ref: 升件#85597 audit/1208-ledger-recon
  - type: doc
    ref: internal/ledger/funding/project_tx.go
---

## 事实/症状

`fin_venue_bill` 源行 INSERT（ON CONFLICT bill_id）先独立提交，
`fin_cashflow` 投影腿后写且不在同事务。投影写败（触发器/连接断/
约束拒）后：源行已占幂等键 → 下次 ingest 重放 `ON CONFLICT DO
NOTHING` 零行直返 → 投影永不再写 → venue 真实现金流永久漏账。
产线实证：fin_venue_bill#23370708 OKB 0.319422 投影零子行，
ledger_diff_okx_OKB 残差 $25.22 纹丝不动；30d 窗无子行源行 385 行。

## 根因

「已记过」判据锚在**源行存在**而非**投影完整**——幂等切面把
「源行在册」误当「业务已完成」。同类写径（deposit/withdraw
T-0149）早已钉同事务范式，本族两径（account bills/asset bills）
未对齐。

## 纪律

1. **源行+投影腿同事务**或**投影可重放**——不可兼得即黑洞温床。
   本仓解=腿组单源行事务化（半截投影不可达：有子行⟹投影完整）。
2. **冲突径不直返**：ON CONFLICT 命中须查投影子行——缺=重投影，
   有=零写。子行判据=`fin_cashflow.source_table+source_ref`。
3. **并发互斥**：ingest 冲突径与日扫恢复径可同抓一源行——
   `pg_advisory_xact_lock(hashtextextended('billproj:'||srcID,0))`
   +锁内子行复检，后到者见子行=幂等零写不双计。
4. **分派函数单源**：新鲜/重放/日扫三径共用同一分派律
   （projectBill/projectAssetBill），防口径漂移。
5. **豁免源口径同律**（审计#85598 姊妹案）：kind 公用≠语义同——
   `kind='interest'` 跨源复用（md_account_events=Earn 应计 /
   fin_risk_decision=DCD 息腿），聚合判据必须钉 source_table。
