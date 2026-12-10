---
schema_version: 2
id: view-writegate-terminal-drift
kind: pitfall
risk: high
status: verified
keywords: [只读投影, 写闸, 终态判据漂移, 幽灵open, latest-act, ops_cto_intake, ops_cto_triage, desk lane, receipt, src_closed]
scope: [派生 view, 写函数闸, act 投影, 分诊/处置面]
summary: 只读投影的「可处置」判定与写闸的「终态拒写」判据各自实现同一业务终态——判据漂移产出「视图里 open、写进去被拒」的幽灵行。修法不是改写闸放行，而是读面镜像写闸终态判据（latest-act 语义逐字对齐：act IS NOT NULL 过滤+ts DESC,id DESC 定序），幽灵行归 closed 态保审计不硬删。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: task
    ref: O-99680（desk:97743 intake open/null vs triage 拒写「已closed/有效receipt」——幽灵open根修）
  - type: doc
    ref: migrations/fin_0388_cto_intake_desk_receipt.sql（desk lane src_closed=latest-act='receipt'）
  - type: doc
    ref: migrations/fin_0385_cto_intake.sql ops_cto_triage v_desk_latest 判据（写闸侧）
---

## 事实/症状

生产 `ops_cto_intake` 中 desk:97743 显示 `state=open`/`triage NULL`
（ctointake top 可见、计入 open 量表），但 `ops_cto_triage('desk',97743,…)`
缺省调用被拒：`desk#97743 已closed/有效receipt`。同一目标两面给出
相反答案——视图说「待分诊」，写闸说「已收口」。全库盘点同型仅此一例
（latest-act='receipt' 且 desk.closed=f 的幽灵 open=1 行），但判据漂移
是结构性的：任何「先 receipt 后迟迟未销」的 desk 票都会复现。

## 根因或策略解释

- **同一终态两份判据、零对拍**：`ops_cto_triage` desk 复活闸判
  `d.closed ∨ latest_act='receipt'`（receipt=施工收口回执，fin_0341/新版
  act_parse 双源产出）；`ops_cto_intake` desk lane 只判
  `closed IS NOT TRUE ∧ promoted IS NOT TRUE`——`closed` 列本身是
  latest-of{close,reopen} 语义（fin_0341②/fin_0387），receipt 不在其内。
  写闸知道 receipt=终态，读面不知道。
- **讽刺点：第三个消费面早已对齐**——`ops_ticket_desk` 视图 w CTE
  （dispatchable 派发面）本就带 `latest act <> 'receipt'` 排除，唯独
  intake lane 漏配。同语义判据多持有方，漏一端=该端产出不可处置行。
- **latest-act 语义必须逐字镜像**：判据=`act IS NOT NULL` 过滤 +
  `ORDER BY ts DESC, id DESC LIMIT 1` 后比对 'receipt'——不是
  「存在过 receipt act」，是「最新 act 是 receipt」。receipt 后被
  reopen/continue 翻 latest 即复活，与写闸 reopen 放行径同判据；
  用 EXISTS(receipt) 会把已复活件误判死。

## 修法与判据

fin_0388：desk CTE 加 `LEFT JOIN LATERAL` 取 rel 最新 act
（`ops_event_act_rel_i` 索引面），`COALESCE(dl.act,'')='receipt'`
→ `src_closed=true` → state='closed'。要点：

- **归 closed 态不硬删**——行仍在 view（state=closed 可审计「已交付
  待票桌销」），`BASE_WHERE state NOT IN ('closed','promoted')` 自然
  滤出可处置面；与 hou lane src_closed 机制同构。
- **写闸零改**——`ops_cto_triage` 拒写语义不动，只消读写矛盾；
  reopen=true+理由径保留给确需重审件。
- **回归锚**=pgstore cto_intake_test ⑩b：receipt 案断言
  `state='closed'`（病灶复现即红）+receipt→reopen 翻 latest 断言
  回 `open`（防过校准误杀复活径）。

## 推广

凡「视图派生态 vs 写函数闸」对同一实体给可处置性结论的设计，先列
**两侧终态判据清单逐条对拍**（closed/receipt/promoted/reopen 全 act
词表过一遍），再动手。判据漂移的标准症状=「读面可见、写面必拒」的
幽灵行——查 `state=open` 但写径报终态拒的件，先怀疑 act 词表覆盖面。
