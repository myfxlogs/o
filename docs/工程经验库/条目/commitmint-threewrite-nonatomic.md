---
id: commitmint-threewrite-nonatomic
title: 开户类多写必须同事务——策略行+迁移行+提案回写分写=半开户孤儿
kind: pit
date: 2026-12-10
source: 工单O-99910（audit#91462 lifecycle_mint_atomic——commitMint 三写非原子）
---

# commitMint 三写非原子（O-99910）

`internal/portfolio/lifecycle/fasttrack.go` `commitMint` 原实现把开户
序列拆成多次独立 `r.pool` 调用：`INSERT fin_strategy` →
`INSERT fin_strategy_transition` → `UPDATE fin_proposal SET fin_armed`。
中间任一写败（连接断/触发器拒/约束冲突）即留**半开户孤儿行**：
策略行已落（state=paper/probe）但无 transition 留痕、提案未 armed——
下轮 admitProposals 同键 ON CONFLICT 命中吸收分支误判"active 行在挂"，
孤儿仓成永久僵尸且审计面不可见。

**判据**：凡"主行 INSERT + 审计/迁移行 INSERT + 父行状态回写"三段式
开户/结算写，三写必须 `pgx.BeginFunc` 同事务；附属记账（摩擦估计/
decision 落账）写败本就容忍可留提交后径，但**不得让它的失败回滚
开户本体，也不得让它的成功掩盖前段失败**。

**修法**：三写入 `pgx.BeginFunc` 单事务，冲突吸收分支（ON CONFLICT
DO NOTHING→提案 armed 复用）同事务内完成保持语义；提交后才跑
chargePaperFriction/decision.WriteEsc（两者 fire-and-forget 契约不变）。

**测试锚**：`mintatomic_test.go`——fin_strategy_transition 前置
触发器注入故障→commitMint 冒泡错+fin_strategy/transition 零残留+
提案未 armed 三断言全验。
