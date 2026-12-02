---
schema_version: 2
id: settle-once-freeze-beats-late-legs
kind: pitfall
risk: critical
status: verified
keywords: [settled_at 一次闸, bill ingest 滞后竞态, 平仓报 +0.0000 假净, 多腿同刻平仓, settled_amount, position_ref 迟腿, fin_cashflow, pushClosed, O-53410]
scope: [internal/ledger settle 结算径, platform/notify pushClosed 平仓报, fin_position.settled_*, DCD settle 径（cmd/core/dcdrecon）]
summary: settle 在平仓 0.2s 后即结算且 settled_at 一次闸永不重算——venue bill 腿 ~27s 后才落账（OKX bill→cashflow ingest 滞后拍），多腿同刻平仓的 trade_pnl/fee 腿全缺席→settled_amount 只剩 funding 历史腿（+0.0256）→平仓报报「净盈亏 +0.0000」净产蒸发。修法=延迟+静默+时帽三段判+迟腿复算+报径 settled_at 门，非改写径。
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: [施工席]
evidence_refs:
  - type: server_fact
    source: postgres
    query: fin_position#190 closed_at=13:08:41.436 settled_at=13:08:41.624（0.2s 后结算）settled_amount=+0.0256（≈10 条 funding_settle 腿合计）；fin_venue_bill 四腿 trade_pnl occurred_at=13:08:40.943 但落账 ts=13:09:08~13:09:09（晚 ~27s）
    observed_at: 2026-12-01T13:09:30Z
  - type: test
    ref: internal/ledger/settle_defer_test.go——TestSettleDefersForLateLegs 旧码红（立即冻结）/TestPushClosedWaitsSettle 旧码红（报 +0.0000 与生产报文逐字一致）
---

## 事实/症状

- 仓#190 COAI-USDT-SWAP 2026-12-01 13:08:40.943 同刻四腿平仓
  （trade_pnl −2.91/−3.56/−0.51/−0.51+费≈−7.68）；经营事件推送
  「平仓：COAI…本轮净盈亏 +0.0000 USD」——净产在报面蒸发；
- 时序：平仓落 state=closed（13:08:41.436）→同一 runner 拍内
  settle 立即结算（13:08:41.624）→venue bill 四腿 27s 后才进
  fin_cashflow——settled_amount 永久冻结在平仓时点的腿集
  （仅历史 funding_settle 合计 +0.0256）；
- spec 嫌疑①（fin_pnl_bucket 谓词漏腿）实证证伪：视图含全部四腿，
  病根不在归因面在结算竞态+报告径读冻结值。

## 根因或策略解释

- `settle()` 谓词 `state='closed' AND settled_at IS NULL`——closed_at
  落位同拍即结算，bill ingest（OKX bill→cashflow）存在秒~十秒级
  滞后拍（多腿同刻 fill 时更显著），结算所见腿集恒缺平仓腿；
- `settled_at` 一次闸终态化——迟到腿入账后无任何重算径，净额冻结；
- `pushClosed` 读 `COALESCE(settled_amount,0)` 在 10min 窗内即推——
  未结算仓按 0 报，未齐净额按冻结值报。

## 修法/预防

- 结算三段判：`cap∨(due∧quiet)`——closed_at 陈过 grace(90s，生产
  滞后 27s×3 余量)且仓腿 ts 静默过 grace 才结；closed_at 超 cap(1h)
  强制结算且腿仍飞→WARN 显形（未齐净额标疑非静默冻结）；
- `resettleLateLegs`：`state='closed'` 已结仓有 `ts>settled_at` 的
  position_ref 腿→净额重算+settled_at 随更（settled_at 非终态化，
  迟腿不蒸发；postmortem 不重审）；**域收窄 state='closed' 钦定**——
  DCD 径（dcdrecon venue 确证值写 settled_*）不落 state='closed'，
  复算勿覆写 venue 确证值；
- 报径门：`pushClosed` 加 `settled_at IS NOT NULL`——未结不推
  （10min 窗内必等结算落位）；O-53410-R2 补丁：扫描窗改以
  `settled_at>now()-10min`（可报时刻）为准非 closed_at——cap 迟结
  （closed_at 出窗、settled_at 刚落）账真报不丢；settled_at 陈窗
  仍拦=重启防刷屏闸语义不扩（迟腿复算 bump 的 settled_at 会重入窗，
  进程内 sent 键去重语义不变）；
- 禁面：不改 fin_cashflow 写径/归因结构——病灶在结算时点非簿记；
- 测试启示：settle 夹具凡断言净额须回推 closed_at 与腿 ts 过
  grace 窗（ageSettle 模式），否则新判下断言的是「仍在延迟」。

## 关联

- `pnl-caliber-subtractive-leak-family`（O-52775 正向归因分桶——
  本案证实 fin_pnl_bucket 谓词无病灶，蒸发出在 settled_* 冻结面）；
- `order-leg-sz-unit-mismatch-naked-bag`（同 settled_amount 假账谱系：
  T-0419 裸袋挂账 vs 本案迟腿冻结——settled_* 皆为时点快照语义）。
