---
schema_version: 2
id: mdaccountevents-lateststate-plaininsert-freeze
kind: pitfall
risk: high
status: verified
keywords: [md_account_events, latest-state, ON CONFLICT, upsert, O-50654, 首事件冻结]
scope: [cmd/core, md_account_events 写面]
summary: md_account_events=latest-state 表（PK venue/channel/ccy/
  inst_id）——plain INSERT 第二事件起 duplicate key 静默死，行
  冻结在首事件；写面必须 ON CONFLICT DO UPDATE。
source: 工单O-50654 实测——binance_stream consume/earn_parking
  两处 plain INSERT 在 testdb 复现 duplicate key 违例
---

# md_account_events 是 latest-state 表——plain INSERT=首事件冻结

## 病灶形

`md_account_events` 现行 schema（fin_0049 T-0167 分链后）=
**latest-state 单行表**：`PRIMARY KEY (venue,channel,ccy,inst_id)`，
`ts` 仅时间戳列不在键内。历史包袱：fin_0005 曾建 append-only
hypertable，fin_0049 DROP 重建为状态化——**两代 schema 并存史**
使「INSERT 即追加」的旧肌肉记忆成坑。

plain `INSERT INTO md_account_events ...` 第一次成功，第二次同键
（venue/channel/ccy/inst_id 全同）→ `duplicate key value violates
unique constraint`。若错误被 `log.Printf` 吞（常见写法），表现=
**行冻结在首事件值**，消费者读陈旧快照直到 ts 超鲜度窗回落——
静默降级无告警。

O-50654 实证：binance_stream.go consume+earn_parking 两处 plain
INSERT——锚测第二事件起 `余额缓存落账败: ERROR: duplicate key`
现形；生产上余额行自 O-50205 部署起只落过首事件（earn_parking
同病 30min 拍每拍皆冲突）。

## 修法

- 写面一律 upsert：`ON CONFLICT (venue,channel,ccy,inst_id)
  DO UPDATE SET ts=EXCLUDED.ts,data=EXCLUDED.data,recv_ts=now()`
  ——dcdrecon.go/fundsave.go 先例同形。
- 新增写面先 `\d md_account_events` 核 PK 再写——表名带
  "events"易误判 append-only。
- 锚测法：同键连写两次断言第二次不炸+值更新（本票
  TestBinanceStreamConsumeWSAPI 双事件锚即此形）。
