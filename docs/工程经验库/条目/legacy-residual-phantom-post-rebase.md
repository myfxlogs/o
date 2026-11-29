---
id: legacy-residual-phantom-post-rebase
title: rebase 后 legacy 残桶不核销=幻影堆积——活跃户已对齐 venue 真值，legacy 余额失去物理对应
kind: pit
date: 2026-11-29
source: 工单#43866（okx:legacy USDT +14902.74=15 行 recon_adjust 修正残留的初始账锚时代遗产，reconview 实测 venue 9471.98 vs 活跃账 9470.91=$1 闭合，legacy 为纯幻影）
---

# rebase 后 legacy 残桶幻影（O-43866）

**坑形**：`<venue>:legacy` 兜底桶（fin_0258 规则 recon_adjust/
unmapped_bill→legacy，frozen 终身标、对拍面天然缺席）在 owner-decree
重锚（rebase_owner_decree）后不核销——重锚已把活跃户逐键对齐 venue
真值，legacy 里残留的历史 recon_adjust 修正余额失去物理对应物，
变成账本纯幻影（okx:legacy USDT +14902.74 实证）。

**判据**：legacy 非零余额≠有钱——核销前必做 reconview 实测
（venue 现读 vs 活跃户账本净）：活跃账与 venue $1 级闭合=legacy
全额幻影；迁任一活跃户（如 funding）必造新差（funding venue 读
是瞬态 ~$50-400 非残桶家）。

**修法**：`recon_adjust` 负额对拍行直核销 legacy 本户
（source_table='ops_event' source_ref=<处置行 id>，class=
'adjustment'，account_id 显式 '<venue>:legacy'）——venue 净不变，
账本总额收敛至 venue 真值（本案 diff 14901.67→1.11）。

**免疫**：每次 rebase_owner_decree 执行后增设核销步——重锚落账
当拍查 `SELECT account_id,sum(amount) FROM fin_cashflow WHERE
account_id LIKE '%:legacy' GROUP BY 1`，非零即按本判据核销；
legacy 设计语义=临时泊位非永久仓，长期非零=漏核销信号。
