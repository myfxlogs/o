---
id: aggregate-writepath-recon-double-track
title: 聚合写径改造——scope 约定须全闸豁免+幂等对账双轨+冷却按未销对齐
kind: pit
date: 2026-12-05
source: 工单O-69200 升件经济学（mktstruct/instcensus digest 化实证）
---

# 聚合写径改造三件套（O-69200 实证）

**坑形**：把逐条写径改聚合 digest（N 行→1 类级行）时，三个隐性耦合
点逐一咬人——

① **聚合 scope 约定（如 `esc_scope='*'`）必须在所有按 scope 判据的
闸显式豁免**：EscGate 复火冷却按 class+scope 判重，digest 全部共用
`'*'` scope→首行落账后同 class 后续 digest 全被判「复火」自锁——
聚合行本身就是合并产物，冷却语义不适用。Go/.sh 两轨都要豁免。

② **幂等对账必须双轨**：原 per-scope 行消失后，按 `esc_scope=<obj>`
查重的对账径全瞎（mktstruct fp 查 `scope=inst` 找不到 scope='*'
digest 行→重启后同事件重火；instcensus reportedTiers 按 scope 批查
→digest 基地每 15min 重报）。修法=聚合 note 内嵌机器可解串
（`bases=` CSV / `fps=` 分号串），对账径加第二轨解析 note；
**升件+观测两事件同收**——经济闸降级的观测行同样算「已报」。

③ **冷却/去重语义须按「未销」对齐**：冷却若数全部升件（含已销），
销案后同 scope 复发被误压=新事证丢失；未销判据必须复用
UndamagedExists 同式升件#id 引证谓词。且调用面已有长 dedupWindow
（如 diff_brief 24h）时更短冷却键=纯冗余不配。

**判别**：聚合改造后跑「重启/重扫」回归——若同 fp 事件二次落账，
九成是对账双轨缺第二轨而非 fp 本身坏。

**修法**：scope 约定先行文档化（'*'=类级聚合档）→全仓 grep
`esc_scope` 判据面逐闸裁定→note 内嵌对账串→观测/升件双事件对账。

**推广**：任何「N→1 聚合写径」改造，先列 scope 的全部消费面
（闸/对账/聚类/渲染）再动笔——scope 是跨件契约不是行内字段。
