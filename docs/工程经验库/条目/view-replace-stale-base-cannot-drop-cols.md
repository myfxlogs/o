---
id: view-replace-stale-base-cannot-drop-cols
title: CREATE OR REPLACE VIEW 迁移重编号≠语义适配——上游列集重构后必须以最新基座重建（O-53450-fix）
kind: pit
date: 2026-12-06
source: 工单#55342+#53450 batch——fin_0347 视图体残留 fin_0341 旧 19 列结构，0346 三层分桌 25 列落地后 cannot drop columns 红（TestAllocin/desklife 等 4 件实证）
---

# 「改了文件名+depends_on」不等于「视图体跟上了上游」——语义适配是独立工序

**病灶**：batch 迁移把 `fin_0345_mech_threecol_gate.sql` 重编号为
`fin_0347` 并把 `depends_on` 指到 `fin_0346_ticketdesk_balance.sql`——
但视图体仍是 fin_0341 时代的单层 19 列结构。0346 已把
`ops_ticket_desk` 重构为三层分桌 25 列（tier/claim_until/
promoted/in_pool/adj_deadline/adj_owner），CREATE OR REPLACE
VIEW 试图把 25 列视图收回 19 列→`cannot drop columns` 硬红，
凡走全链迁移的 DB 测试全灭（TestAllocin+desklife 族 4 件实证）。

**根因**：`depends_on` 只保证**施加顺序**，不保证**语义基座**。
rebase/renumber 是机械工序，视图体是否以最新上游列集为基是
语义工序——两者在迁移文件里长得像（都改头部两行），实际是
两件事。审视迁移 diff 时只看「depends_on 指对没有」会漏掉
「视图体本身还是不是旧世界」。

**修法**：凡 `CREATE OR REPLACE VIEW` 触及他迁移已建视图，
视图体必须**逐字取上游最新版本为基**，只叠本迁移的谓词/
列 delta——本例=d2 CTE 加 `mech_ok` 单源谓词列+w 排位集
`AND mech_ok`+d3 dispatchable `AND mech_ok`（0346 新增
level=1 P1 快道会旁路谓词闸，dispatchable 必须同闸否则
P1 机制票缺栏照派）。final SELECT 列清单与上游逐列一致，
零列增删；上游已落地的 app_config/lifecycle 登记不重复写。

**推广判据**：迁移审查清单加一条——「本迁移 CREATE OR
REPLACE 的对象，上游最后定义在哪个迁移？视图体/函数体是否
以那份为基逐字起步？」重编号迁移是高发场景：批量 rebase
时文件名和 depends_on 会被机械更新，**视图体不会自己长
新列**。

**反证条件**：若上游重构只加列不改既有列语义，旧视图体
CREATE OR REPLACE 仍会因「少列」被拒——PG 不允许 DROP
列，故「加列型重构」同样触发本坑，非仅删列/改列型。
