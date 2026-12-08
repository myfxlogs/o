---
schema_version: 2
id: freq-probe-raw-count-vs-incident
kind: pitfall
risk: medium
status: verified
keywords: [频率探针, raw count, 写放大, 破门, breakglass, ops_event, count语义, 误报升温]
scope: [scripts/breakglass_lib.sh, ops_event 事件行计数探针族]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 频率探针直接 count(*) 事件行=把写放大当使用次数——授权面每次写入皆有效行（重试/多写径天然产生同靶多行），raw count>阈即误报滥用升温；频率语义=业务事件数（案），须按业务键（靶×时段桶）合并后计数
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: ticket
    ref: O-84363
  - type: position
    ref: ops_event 急诊破门×4 同靶sha:be2ac607 同小时窗（2026-12-08 手术刀令）raw4>3 误报 breakglass_freq
---

## 事实/症状

`bg_watchdog` 频率探针 `count(*) FROM ops_event WHERE event='急诊破门'
AND ts>30d` raw 行数>3 即升 `breakglass_freq`「滥用升温」。实证：
2026-12-08 业主「手术刀」令同一破门（靶=sha:be2ac607…）80 秒内落
4 行（写径重试/多调用方各落一行——每行皆合法有效门），raw=4 越阈
误报；案数口径（同靶×小时桶 GROUP BY）=1 不越阈。

## 根因

append-only 账的行数≠业务事件数。授权/审计面天然允许同一逻辑事件
多行落账（幂等键在行 id 不在业务键），凡「数行当数事」的探针都中
此招——方向恒为误报（多报非漏报），但误报升温=狼来了噪音同病。

## 纪律

1. 计数探针先问「数的是什么」：行数 or 案数——业务键合并
   （GROUP BY 业务键×时段桶）后再比阈。
2. 授权面多行写不冤案：急诊破门每行皆有效门（gate 按行判定正确），
   频率探针才需案数口径——两消费面口径不同勿混改。
3. 量表行标口径字（「破门案30d」）防读者拿 raw 行数对账时误判漂移。
