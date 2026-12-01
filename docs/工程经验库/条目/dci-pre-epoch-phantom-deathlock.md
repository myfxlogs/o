---
schema_version: 2
id: dci-pre-epoch-phantom-deathlock
kind: pitfall
risk: critical
status: verified
keywords: [dcd_baseline, dcd_settle, 纪元前史单, 幽灵敞口, death_gradient, fin_position_view, venue纪元, fail-closed静默重试, 升件显形, binance dci]
scope: [internal/ledger/funding, binance, dci, fin_risk_decision, fin_position_view, risk闸]
summary: venue 入册前已结算史单被补建 dcd_baseline，其结算腿因缺结算时点行情永久 fail-closed——基线永不退役成幽灵敞口计入 risk 总敞口分子，触 death_gradient 锁死全系统开仓
first_seen: 2026-11-30
last_verified: 2026-12-01
skills: []
evidence_refs:
  - type: task
    ref: O-52774（账本纪元律+dciFixing 相对陈旧+结算滞留升件三修）
  - type: server_fact
    source: postgres
    query: SELECT intent->>'ordId',intent->>'amt',ts FROM fin_risk_decision WHERE intent->>'op'='dcd_baseline' AND intent->>'venue'='binance'
    observed_at: 2026-11-30T07:08:24Z
    server_revision: "fin_risk_decision #35631~#35634 四行 ordId=bnd-dci-18549966/18549738/18538465/18537557 合 USDT 1799 零 dcd_settle 配对"
  - type: doc
    ref: internal/ledger/funding/binance_dci.go
---

# 纪元前史单回灌=幽灵敞口锁死全系统开仓（O-52774）

## 病灶

binance DCI 簿记件 `bookDCI` 对 SETTLED 仓走「先补 dcd_baseline
再 bookDCISettle」两段式：venue 入册（fin_venue_roster.created_at
2026-11-30 01:00）前 46~49 天就已结算的四张史单（settleDate
2026-10-12~15）被照样补建基线，而结算腿需要 settleDate 前最近的
md_ticks fixing——O 那时对币安零观测零采集，tick 结构性缺席，
每拍 `DCI fixing 无 tick` fail-closed。**先补基线再结算的两段式
遇第二段永久 fail-closed=基线永不退役**：fin_position_view
kind='dcd' 幽灵 $1,799 常驻——该视图是 risk.dcdExposureUSD 源，
总敞口 2199 > max_exposure_usd(6000)×death_factor(0.1)=600，
death_gradient 自 2026-11-30 07:08 拒掉全部 open 意图（含执行径
演习），probe→live 毕业链冻结 ~1 天无人知（静默重试环无出口）。

## 加深病灶：陈旧度量错参照系

`dciFixing` 旧判 `time.Since(ts) > 72h` 量的是 tick 距「现在」——
凡迟于结算 72h 才簿记的仓，即便结算时点 tick 完好也恒判「陈旧
超窗」。陈旧度必须量**相对事件时点**（settleTs.Sub(ts)>72h）。

## 修法（账本纪元律）

- epoch=`fin_venue_roster.binance.created_at`（venue 入册时点=观测
  面起点），每拍读一次传入；settleDate<epoch=纪元前史单：
  (a) 无基线→整单跳过零写（dci_pre_epoch_skip——史单不属本账期）；
  (b) 有基线无结算→写「纪元前作废结算」：dcd_settle 凭据 **ccy=''**
  （防 FundCcy 把 venue:funding/earn×ccy 注册成基金币域——作废单
  无真实回款）+dcd_in 本金腿互抵；**息腿禁写**（纪元前收益不属
  本账期臆造禁）。幂等=dcd_settle×ordId 唯一索引。
- epoch 读败/名册无行→不走 (a)(b) 行为同现状（不猜纪元）。
- (c) 陈旧判改 `settleTs.Sub(ts)>72h`；(d) 纪元内 SETTLED 滞留
  >24h→escpost.Insert 升件 `dci_settle_stuck`×ordKey 一次（同 scope
  未销不重升）——fail-closed 重试环必须有显形出口。
- 被否：补算史单（无事实源=臆造账）；K 线近似 fixing（行权价附近
  判错比不簿更毒）；直接删基线（凭据只增不改铁律）；调
  max_exposure/death_factor（把业主钦定能力收缩机制当病修）。

## 教训

1. **venue 接入须钉账本纪元**——新户接入时 venue 侧历史仓单不属
   本账期；无纪元判=观测面起点前的事实被回灌成当期货。
2. **「先补基线再结算」两段式遇第二段 fail-closed=基线永不退役
   =幽灵敞口**——成对凭据的补齐设计要预设「第二段永远不来」的
   退役径，或让第一段也等得起。
3. **陈旧度/时限判量相对事件时点非相对 now**——迟处理场景下
   相对 now 的窗口把「完好但事实旧」误判成「数据陈旧」。
4. **fail-closed 静默重试环必须有显形出口（升件）**——本案幽灵
   值污染 risk 闸分子锁死全系统开仓 ~1 天，期间每拍只留一行
   「跳过续扫」日志，无任何告警通道显形；重试>24h=该升件。
