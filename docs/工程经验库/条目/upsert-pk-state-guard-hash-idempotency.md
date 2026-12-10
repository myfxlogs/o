---
id: upsert-pk-state-guard-hash-idempotency
title: PK+UPSERT 权威面必须态机守卫——同 hash 幂等重放+official 禁降级+重述须证据
kind: pit
date: 2026-12-10
source: O-99995 perfnav strike（CTO 裁定②③——cf2fedb4e/912af20e6 复审驳回轮）
---

# 裸 UPSERT=状态可被低级态覆写（perfnav fin_perf_nav_strike 实证）

**坑形**：`nav_date PRIMARY KEY + ON CONFLICT DO UPDATE` 看似幂等，
实则**任何后到的写都能把 official 行覆写成 shadow/rejected**——
重算失败、collector 降级、重放乱序全部能静默降级已确认的官方值。
CTO 裁定②：同日 official 存在后 shadow/rejected_incomplete 禁覆写
且 strike+input 原样不动；official→official 重述须显式 restrike
evidence。

**修法（双层 fail-closed）**：
1. **writepath 第一层**：事务内 `SELECT state,input_snapshot_hash
   ... FOR UPDATE` 先判态再写——同 hash=幂等重放直接返回（不
   触发 UPDATE）；official 存在→新态非 official 拒；official→
   official 异 hash 须 `RestrikeEvidence` 非空。
2. **schema 第二层**：`BEFORE UPDATE` 触发器同规则兜底——绕过
   writepath 的直 UPDATE 同样被拒。

**连带坑（裁定③）**：幂等判据 `input_snapshot_hash` 必须覆盖
**全部影响产出的输入**——腿级每字段（valuation_model/
confidence/price_source/post_epoch_flow/recon_note/
shadow_base_proven/earn_recon/evidence_ref…）+collector 读败
声明 `missing`+`units_outstanding`+枚举基/intraday/strike 级
声明。漏一字段=该字段漂移不改 hash=no-op 短路把合法更新吞掉
（实证：missing 不入 hash 时 official→rejected 被误判幂等
重放放行）。rejected 态也必须落 hash——否则 rejected 重放
无法幂等判重。

**判读**：凡「PK upsert 当幂等」的权威面，先问三件事——
①低级态能否覆写高级态？②重述要不要显式证据？③幂等 hash
覆盖的是不是全部输入（含失败声明面）？三问缺一即洞。
