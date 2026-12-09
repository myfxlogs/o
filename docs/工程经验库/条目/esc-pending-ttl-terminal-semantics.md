---
schema_version: 2
id: esc-pending-ttl-terminal-semantics
kind: pitfall
risk: medium
status: verified
keywords: [ops_esc_pending, market_structure, TTL, stale digest, 扫雪treadmill]
scope: [scripts/cognition/esccompact.py, market_structure, 唤知队列]
summary: 待决升件是有时效命题不是永久事实框——非持仓市场信号逾 24h 须机械降观测/归档；压实不得把陈件重生成新待决 digest 续命。
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: doc
    ref: scripts/cognition/esccompact.py
  - type: server_fact
    source: postgres
    query: "SELECT id,esc_class,esc_scope,age_s FROM ops_esc_pending WHERE esc_class='market_structure' ORDER BY age_s DESC"
    observed_at: 2026-12-07T10:58:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

工单#78870 取证：1h/4h 战术 rapid_move/digest 挂 pending>48h 仍占
valence 顶（#71949/#72132/#72512 同族）；esccompact 只在同 tier≥4 时
压实，少量噪声无消费者便永驻待决，形成「扫雪 treadmill」。2026-12-07
干跑实面仍有 STRK/OL/HBAR 三条 35h+ 非持仓 market_structure pending。

## 根因或策略解释

append-only 只保证原始事实不丢，不代表「待决命题」永久有效。市场结构
1h/4h 信号是战术时效命题：24h 后原命题已灭，继续占 ops_esc_pending
会把队列语义从「现在需要认知处置」腐蚀成「历史事实再读一遍」。若压实
器先把陈件打包成新的升件 digest，等于给噪声续命，根因未除。

## 处置

- `esccompact.build_plan(..., stale_after_s=86400)` 先切出逾 TTL 的
  非持仓 market_structure（逐条、类级 `*` digest、旧 `digest_tier_*`
  同轨），再跑 fresh tier 压实——TTL 优先，陈件不得重生为新待决。
- 陈件汇总落 `event='观测'`、`esc_scope='stale_digest'` 的 append-only
  归档行；原升件用显式 `升件#id ... 销——机械TTL归档` 处置行闭环。
- `market_structure_pos` 不进 TTL 归档径——持仓敞口实时风险语义不降。

## 证据

- check: `python3 scripts/cognition/esccompact_test.py`
- result: PASS——覆盖逐条/类级 digest/旧 compact digest 三型 TTL 归档、
  持仓面同龄不销、同龄四件不再重生成 fresh pending digest。
- ref: 工单#78870；生产干跑 `close=3 digests=0 stale_rows=3`。

## 反证条件

- check: 部署后查 `ops_esc_pending` 中非持仓 `market_structure` 且
  `age_s>86400` 的行是否持续存在（排除 dispatcher 单拍滞后）。
- falsifies_when: 陈件仍长期 pending，或持仓 `market_structure_pos`
  被 TTL 归档径销掉——本条处置失效须重审。

## 适用边界

只适用于非持仓市场宽面信号；持仓/钱径/对账/部署类升件不能套用统一
TTL。TTL 是命题时效边界，不是删除历史事实——原始 ops_event 行仍
append-only 可查。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：复发闸为 esccompact_test.py 随 check_all
  script-light 桩谱执行；生产面可用 ops_esc_pending 龄查询复验，
  现无适配 gauges 表）
