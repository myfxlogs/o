---
id: esc-writepath-dual-track-ticket-gate-bypass
title: 升件写径二轨——裸 INSERT 绕票抑闸（ledger 直写升件不认开工单）
kind: pit
date: 2026-11-29
source: 工单#47357（internal/ledger/diff_brief.go 裸 INSERT ops_event 升件绕 escInsert 票抑闸+写径二轨；#47358/#43866 同根实证）
mech: [mech#单源失明]
---

# 升件写径二轨——裸 INSERT 绕票抑闸（工单#47357）

## 案情

`internal/ledger/diff_brief.go` 账实差机读进水口用裸
`INSERT INTO ops_event(...,'升件',...)` 直写——绕过 `cmd/core`
`escInsert` 的工单票抑闸（scope 有开工单未销/挂起在期→静默让位）。
后果：对账类升件不认开工单——票已立案管催，探针仍照升，信号面双轨
（#47358/#43866 同根实证）。同时其「窗内未销才抑」dedup 内联在
调用点，与 escInsert 径语义异形=写径二轨。

## 判据/修法

- **升件落账唯一 Go 径**=`internal/platform/escpost`：
  `Insert(ctx,pool,class,scope,note,dedupWindow)` 三段单源——
  `TicketSuppressed`（票抑谓词，与 desk 语义层 ops_event_act 同源）
  → `dedupWindow>0` 时 `UndamagedExists`（窗内同 class+scope 未销
  升件抑，销案引证=后续 note 载「升件#<id>」/区间）→ INSERT。
- `coreService.escInsert` 改委 escpost.Insert(dedupWindow=0=原行为
  只票抑)；ledger diff_brief 改 escpost.Insert(dedupWindow=24h)
  ——票抑闸补建+内联 dedup 单源化一步到位。
- **fail-open/closed 异判例保留**：票抑读败=fail-open 照插
  （升件优先）；去重读败=fail-closed 不插（防刷屏）——两闸语义
  不同不可混。
- import 方向白名单加 `internal/ledger -> internal/platform/escpost`
  （D-514 分层门禁，scripts/check_import_direction.sh）。


## 补强实例（工单#52625，2026-12-01）

词面轨变体：`internal/guard/anomaly.go` 票抑段自写 SQL「处置行词面
猜销/挂」——不裸 INSERT 但**谓词本身再实现**=同源脱层：词面轨把
任意 act='note' 纯注处置行（52454 not-before 补载键行）当销票杀抑
第一支路，仓42 升件 17min 复火双发（#52531/#52589）；escpost act
语义层同刻 tick=1 仍活=双轨脱层实锤。修=anomaly.go 票抑段整段替换
escpost.TicketSuppressed 调用（A007 锚测：开工单抑/补载不杀抑/销票
复火）。判据加固：**禁再实现票抑谓词**（词面猜 act 语义=必脱层，
ops_event_act 触发器解析层是唯一真源面）——调用 escpost 或加 demand。

## 免疫判据

- 新升件写径禁裸 INSERT ops_event(event='升件')——一律 escpost.Insert；
  .sh 面归一=scripts/ops_esc()（fin_0228 函件），两轨=本包+函件。
- 票抑/去重谓词改动只改 escpost 一处；新增 dedup 需求走
  dedupWindow 参数不另起查询。
- **坑中坑**：ops_event_act 是表非视图（fin_0191），act 由
  ops_act_parse 触发器派生；close 词位 fin_0209 收窄=「工单#<rel>」
  后 ≤2 空格内 销案|已销|销票|销[——：:，,+$]|销$|裁定落+销——
  「验收销」类中缀不销票（测试夹具踩过，receipt 误判）。
