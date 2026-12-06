---
id: mt5-realized-deal-atomic-key
title: 平仓 realized 簿记键粒度=deal 级原子键——仓票聚合键 partial close 丢段+双径必须同键
kind: pit
date: 2026-12-07
source: 工单#56150（XMGLOBAL/MT5 O单平仓 realized 无 canonical 落账径，$39.44 靠 recon_adjust 消差）
---

# 平仓 realized 落账径三踩（mt5 tradebook O-56150 实证）

**坑形**：venue 平仓 realized PnL（Profit+Swap+Commission+Fee）若无
canonical 落账径，只能靠 recon_adjust 消差=治标（差额沉没进调整腿，
venue↔账本因果断链）。即便有径，两个结构性坑：

1. **键粒度错=丢段**：用仓 ticket（position ticket）做幂等键——
   partial close 多段 realized 同仓票必撞键，后段被幂等闸吞=静默丢账。
   deal TicketNumber 逐段唯一=天然原子键（流帧 Deal.TicketNumber ↔
   轮询行内嵌 DealInternal 同域可得）。
2. **双径不同键=双记/漏记**：流径（OnOrderUpdate 推送）与轮询径
   （OrderHistory 拉取）若各用各的键，同一笔平仓两边都落=双记；
   各落各的键域又互不幂等=漏记。正解=双径共享同一原子键
   （deal 票），先至者落账、后来者被精确闸吞——序无关。

**判别**：对账差≈已实现盈亏量级且 venue balance/equity 对得上、
账本缺 trade_pnl 行——先查平仓事件有没有 canonical 簿记径，
不是先上 recon_adjust。

**修法**（O-56150 先例）：deal 级原子键（source_ref=deal
TicketNumber）+ mt5_deal_uk 硬约束 + manual_dup 容差窗 +
23505 竞态兜底；行级残差守恒兜底（deal 谱外分量 swap/佣金不嵌
 deal 体的 broker 行形→负行票键独名簿记，负键域与 venue 正票号
 永不互撞）；position_ref 归仓双索（comment=clOrdID ∨
 venue_ticket=仓票回落）。

**连带坑**：①deal/posTicket 可超 int4（>2^31）——SQL 参数大票域
 须 `::bigint` 显式锚，否则 pgx 按 int4 编码溢出写败；②venue 推送
 流桩件 Subscribe/On* 双面都要桩——只桩订阅面不桩流面=会话链
 nil 指针 panic（stubSubs/stubStrm 补件实证）；③大文件棘轮
（check-lines>300）——簿记核按域拆文件（tradebook→realizedbook）。

**推广**：凡「venue 事件→账本行」的采集径，幂等键必须取**事件原子
粒度**（deal/tick/fill）而非聚合粒度（order/position/bar）；多径
采集（推送+轮询+补拉）共享同键是防双计的唯一结构保证。
