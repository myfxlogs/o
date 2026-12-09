---
schema_version: 2
id: dcd-tier2-pnl-attribution-blindspots
kind: pitfall
risk: high
status: verified
keywords: [dcd, tier2, position_ref, fin_cashflow, tier2Book, fin_risk_decision, evladder, allocin, allocshadow, shadow族, O-71170]
scope: [cmd/core/dcdlegs.go, internal/earn/tier_book.go, internal/earn/worker.go, cmd/core/evladder_beat.go, cmd/core/evladder_dcd.go, cmd/core/allocin_book.go, cmd/core/allocshadow_book.go]
mech: [归因断链, 静默吞写, 枚举无界]
immune_layer: [机制防呆]
summary: DCD tier2 三连盲——fin_cashflow 腿 position_ref 恒 NULL 断 PnL 归因链；tier2Book 写败仅 log+rej 计数无持久升件致生产零行无痕；evladder/allocator 对 dcd:okx:tier2 族全盲。修法=ordId→exec→position 两段确证链+歧义 fail-closed 审计行；写败 durable 升件+24h gap 审计；shadow 族全链补齐且枚举证据加 30d 时效窗防迁移种子凭据永久续命
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [dcd tier2, PnL归因, fin_cashflow, tier2Book, evidence_ladder, allocin, allocshadow]
evidence_refs:
  - type: ticket
    ref: O-71170
  - type: doc
    ref: 升件 DCD PnL 归因/可见性三缺陷（position_ref NULL+tier2Book 零行+allocator 盲族）
---

## 机理

**盲① position_ref 断链**：`dcdCashPost` INSERT 不带 position_ref 列，dcd_out/dcd_in/利息腿全落 NULL——下游 PnL 归因（position→strategy→family）在 cashflow 层断链，只能靠 source_ref=凭据 id 反查，历史腿永不可补（append-only）。

**盲② 静默吞写**：`tier2Book` 对 fin_risk_decision/ops_event 两写面失败仅 `w.rej.Inc("write_err")`+log——无 durable 升件、无重试语义，生产 tier2Book 零行长期无痕（重启即失计数）。

**盲③ 枚举全盲**：evlSubjects 四源并集无 dcd 族；allocator(ain)/allocshadow(ash) 前缀派发无 `dcd:` case——DCD tier2 仓再多也不进证据阶梯/分配帧。

## 修法锚

- `dcdPosRef` 两段确证：①`venue_ord_id`→fin_execution→fin_position **无 state 过滤**（settle 腿在仓平后才写必须仍可归因）；②productId 唯一非终态仓兜底；两段任一歧义→posID=0 fail-closed+`dcdAttrAudit` 同事务落 ops_event 升件（esc_class=dcd_cash_attr_ambig）。历史 NULL 腿不回填。
- `tier2BookEsc`：两写面失败后 durable 升件；`tier2BookGapAudit` worker scan 末拍对无 dcd_open 痕 exec 行 24h 去重升件——静默零行兜底。
- `evlDcdTier2Evidence`/`ainDcdTier2In`：经 source_ref→ordId→exec→position 凭据链读 fin_cashflow（历史 NULL position_ref 腿仍可归因）；worst_loss=dep 保 DCD 转换风险语义；`extra` 段载 dep/npos/dw/dist/k/spot/apr/din/dout/iy。
- **枚举时效窗**：dcd:okx:tier2 入集=在持仓 ∨ 近 30d exec（open/legged 不限龄）∨ 近 30d 凭据——fin_0043 迁移种子凭据（ts=2026-10-21）与陈年 exec 不续命族命，否则新族永远 fam_absent=verdict=fail。

## 验证锚

- check: `TestDcdBaselinePosRefOrdid`/`Ambig`/`ProductFallback`/`TestDcdSettlePosRefSplit`/`TestDcdShadowFamily`（cmd/core/dcd_pnl_attr_test.go）
- check: `TestTier2BookEscDedup`/`TestTier2BookGapAudit`（internal/earn/tier_book_audit_test.go）
- check: `TestEvlAcceptBeatSmoke`——时效窗修后 verdict=clean 回归绿（窗前 fam_absent 污染实证）
- ref: O-71170 worktree fix 支（check_all full 绿戳在案）

## 反证条件

- check: 新 DCD 腿 fin_cashflow.position_ref 仍落 NULL（在证仓可确证仍不写）
- check: tier2Book 写败后 ops_event 无 dcd_cash_attr/tier2 相关升件行
- falsifies_when: position_ref 归因改走 venue 直连键或 cashflow schema 加固约束时本链需重审

## 适用边界

position_ref 归因限 OKX DCD tier2 径（venue_ord_id 方言）；他 venue/产品族若复用 dcdCashPost 需先验 venue_ord_id 键域。30d 窗为拍脑袋保守值——DCD tenor 实测以周计，settle 滞后天级，30d 已含足缓冲；若未来出现月 tenor 产品需上调。tier2Book gap 审计依赖 worker scan 在跑——worker 停摆时升件面同步停摆（心跳另册）。

## 伴生量表（T-0332 强制）

- gauge_name: dcd_cashflow_posref_null_rate
- class: 谱系待归
- query: SELECT count(*) FROM fin_cashflow WHERE kind LIKE 'dcd_%' AND position_ref IS NULL AND ts>now()-interval '7 days'
- threshold: 0（复发=新 DCD 腿归因断链实证；口径=近 7d 新增腿，历史存量 NULL 不计——append-only 不可回填已在案）
