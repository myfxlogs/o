---
schema_version: 2
id: okx-account-partial-push-phantom-zero
kind: pitfall
risk: high
status: verified
keywords: [okx, websocket, account channel, event_update, partial update, "details[]", md_account_events, tradingFundMap, ledger_diff, phantom diff, 分量明细缺, O-70880]
scope: [internal/data/okxpriv, cmd/core/restlive.go tradingFundMap, internal/ledger/recon, OKX unified account, ledger_diff 探针]
mech: [单源失明]
immune_layer: [canon]
summary: OKX WS account 频道 event_update 只推变动币 details[]——采集器逐帧原样覆盖单行快照，recon 读最新帧把「帧缺席币」当 0→持仓币 phantom ledger_diff（SATS $24.99 实证）；修法=采集侧按 ccy 合并 details 或对账侧缺席币 REST 兜底
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: [okx-private-ws, 协议面取证]
scenes: [ledger_diff, 账实差, 对账假差]
evidence_refs:
  - type: ticket
    ref: O-70880
  - type: doc
    ref: internal/data/okxpriv/parse.go:94
  - type: doc
    ref: cmd/core/restlive.go:48
  - type: server_fact
    source: postgres
    query: SELECT data FROM md_account_events WHERE channel='account' ORDER BY ts DESC LIMIT 1
    observed_at: 2026-12-09T01:38:00Z
    response_hash: ""
---

## 事实/症状

ledger_diff_okx_SATS 升件：台账 SATS=+3,948,014,214（≈$24.99）vs venue「App实读 0 SATS（分量明细缺）」。
实测 venue 真值：OKX REST `/api/v5/account/balance` trading 户 SATS cashBal=eq=availBal=3,948,014,214（eqUsd≈$24.86），资金户=0；台账 fin_cashflow 净额与 venue 分毫不差——**账本没错，是 venue 读面说了谎**。

## 根因或策略解释

OKX 私有 WS `account` 频道推送两态（OKX 官方文档+第三方 SDK 双证）：
- 首拍/周期快照=全量 details[]（仅非零 eq/availEq/availBal 币）；
- `event_update`=**部分更新，只含本次变动币的 details 行**——文档原话「apply currency updates to your existing store; do not discard currencies absent from a partial update」。

`internal/data/okxpriv/parse.go:94` 把每帧 `data[]` 元素**原样** upsert 进 `md_account_events` 单行（键 venue/channel/ccy/inst_id）——最新行=最后一帧，部分推即部分帧。
`cmd/core/restlive.go:48` `tradingFundMap` 取 `channel IN ('account','balance_and_position') ORDER BY ts DESC LIMIT 1` 的最新帧解 `details[]`，`cashBal+stgyEq≠0` 才入图——**帧里缺席的币=不在 map=对账当 0**，无 per-ccy 新鲜度/存在性校验，REST 兜底只在整帧缺/零和时触发。

后果：任一余额变动（哪怕只动 USDT）→ event_update 覆盖快照行 → 直到下一次全量快照前，所有未动币对 recon 隐身 → 持仓小币 phantom diff。告警呈间歇性（非每拍必发）因全量/部分帧交替+对账拍距赛跑。

## 处置

核销侧（O-70880 结论）：SATS 疤=读面假差，**台账零调整**；OKB 疤=真簿记黑洞（单 bill 投影缺失），已由日结重投影自愈。
机制侧修法（建议立项，未施工）：
- 首选采集侧根修：`okxpriv` 解析时把 details[] 按 ccy 合并进累积态再写行（`lastEq/lastAvail` 已是同语义内存累积件，DB 写面未用它）——全消费者同愈；
- 备选对账侧：recon 白名单币在帧缺席时 REST `/account/balance`（钦定保留面）逐币补读，缺席≠0。

## 证据

- check: `psql fin_venue_bill` SATS 16 行全 type=2 现货买卖重放，净额=+3,948,014,214=疤额=venue cashBal=fin_cashflow 净额
- check: `psql md_account_events` account 帧 details[] 10 币含 SATS cashBal=3948014214（全量快照帧实拍）
- check: OKX docs-v5 account channel + rust-okx/go-okx SDK 注释「partial update」「only non-zero currencies in snapshots」
- ref: 工单 O-70880 归因报告 docs/O-70880-ledger-scar-forensic-2026-12-09.md

## 反证条件

- check: 抓到 event_update 帧 details[] 实含全量币 → 机制证伪
- falsifies_when: 生产帧显示 OKX event_update 也发全量 details，或 phantom diff 另有根因（如 venue 过滤/键域错配）实证

## 适用边界

仅 OKX `account` 频道消费径（`md_account_events` 最新帧单行存储+按 details[] 聚合的读者）。`balance_and_position` 频道帧形不同（balData/posData），不受此害；REST `/account/balance` 兜底径天然全量不受此害。凡「最新帧当全量快照」的读法皆同险。

## 伴生量表（T-0332 强制）

- gauge_name: ledger_diff_phantom_alerts
- class: 谱系待归
- query: SELECT count(*) FROM ops_event WHERE esc_scope LIKE 'ledger_diff_okx_%' AND ts>now()-interval '24 hours'
- threshold: 0（任何复发=机制未免疫实证）

## 修复落账（O-97743，2026-12-09）

首选+备选双案全落地：

- **采集侧根修**：`internal/data/okxpriv/parse.go`——privMsg 增
  eventType/curPage；Collector.acctDetails 按 channel→ccy 累计 details
  行原文，snapshot 首页（eventType=snapshot ∧ curPage≤1）重置=权威
  全量、event_update/续页/无 eventType 只并入；落行 details=累计全集
  （ccy 序稳定）+`frameEventType` 留痕原帧语义。零值行照常覆写。
  `balance_and_position` 同径（同 details[] 形）。
- **对账侧防线**：`internal/ledger/recon_acct.go` reconAccounts——
  okx:trading 账户域键「缺席+台账有量+未抑制」行批量调
  `Runner.WithOKXBalanceVerify`（run.go 新挂点）→cmd/core
  `okxBalanceREST`（restlive.go 自 tradingFundMap 兜底段抽单源，
  cashBal+stgyEq 口径）：REST 有值→x.eq 实读判+vparts 补
  rest_fallback 分量；证实缺席→eq=0 真差照报；REST 败→suppressed
  让位不判+recon_probe_failed 计数。触发面=wl 键限目标持仓币，稳态
  零 REST 调用；帧语义不门（缺席嫌疑独立于帧型成立）。
- **桩测**：`okxpriv/partial_merge_test.go`（部分帧保留/真零在场/
  snapshot 重置/frameEventType 留痕）；`ledger/recon_verify_test.go`
  （REST 有值不判/取证败让位/证实缺席照报真差三态）。
