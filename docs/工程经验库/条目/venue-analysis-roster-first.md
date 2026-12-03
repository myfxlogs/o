---
schema_version: 2
id: venue-analysis-roster-first
kind: pitfall
risk: high
status: verified
keywords: [venue窄角, roster先入, 同类对象一致性, 账户面碎片, 取证顺序]
scope: [process, forensics, venue, analysis]
summary: 诊「CFD 为何零开仓」先入 exness/mt5 标签猜查——roster 一行就写着 xmglobal=active/exness=disabled 却没先读：venue 域取证第一查必须是 fin_venue_roster 活性面，禁从记忆里拿 venue 假设
first_seen: 2026-12-03
last_seen: 2026-12-03
evidence_refs:
  - type: owner_critique
    ref: 业主令2026-12-03④「为什么查了没账号的exness而没有查活着的XM」
---

## venue 域取证 roster 先入律——记忆假设=窄角取证之源

- **实证**：2026-12-03 诊「今日 CFD 零开仓」，外席凭会话记忆碎片
  （方言mint 键 exness:3838298、旧脉络）直接从 venue='exness'/'mt5'
  标签开查，绕了一圈才发现 fin_venue_roster 一行即载
  `xmglobal={collect,execute} active` / `exness=disabled（业主令
  11-27 退役）`。XM 才是活户，exness 连账号都没了。
- **病灶**：取证从漏斗中层（fin_strategy venue 标签）切入而非从
  活性真源（roster）切入——venue 标签是遗留碎片（'mt5'=XM 泛称
  遗留 vs 'exness' 具名，语义不一致），记忆假设在多 venue 时代
  必然错配。
- **律**：
  ①**venue 域一切取证第一查=fin_venue_roster 活性面**（proto/state/roles/login
  /cred_ns），活性集没建立前禁对任何具体 venue 下判词；
  ②**跨 venue 分析按 proto 切（cfd/cex/dex）不按 venue 枚举**——
  roster.proto 已是一等抽象，CFD 面新增账户时自动在集内，
  枚举式查询=每接一户就盲一户；
  ③同类对象一致性（code-audit 三维度同律）：分析覆盖面必须
  对齐 roster 活性集，「看到 1 个账号 1 个小角度」=取证残缺的
  显式失败，非收敛结论。
- **前瞻警**：CFD/venue 接入会越来越多——venue 键具名碎片化
  （mt5 泛称遗留）+枚举式查询的组合，必然产出窄角分析。
  治本票级候选：venue 语义归一（broker/账号维度一等化）另立题；
  本条先锁方法论——入口正确则碎片不伤。
