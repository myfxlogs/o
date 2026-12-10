---
schema_version: 2
id: nav-multimodal-legset-flap
kind: pitfall
risk: high
status: verified
keywords: [NAV, 残差, nav_residual, 账房, 对账, books_beat, money_card, 活读腿, 多峰]
scope: [cmd/core/money_card.go, cmd/core/nav_live.go, cmd/core/binance.go, internal/ledger/report/run.go, internal/data/okxpriv/parse.go, cmd/core/books_beat.go]
summary: NAV 是单点活读合成值——腿集合静默 flap（帧频道竞态/活读瞬态缺行）产多峰序列，点采样差分把模式错配读成幽灵 ΔNAV；O-99700 实证三模式 ±$1.5k~$4.4k 跳变，残差升件主因=口径缺陷非账实差
---

## 坑形

`ccy='NAV'` 行=每次 o-core 重启后 `navSnapshot` 一次性活读合成
（trading 帧+funding/earn REST+binance+MT5+dcd），**不是连续真值
序列**。任何一腿静默缺席都不报错照写 → 同一时刻 NAV 落在多个
模式上；下游 beat 拿相距 ~20h 的两点作差，模式错配即产幻影残差。

## 实证锚（O-99700，2026-12-09）

- 中低模式 NAV≈10805：`fin_recon_component` 证 `okx:trading` USDT
  venue_total=**1500.0000000088**，与 ledger USDT 正常−低差
  **恰好 −1500.0000** 分毫不差——交易户整腿缺席。
- 深低模式 NAV≈7894：BTC=−0.0710 vs 正常 +0.0215，差 0.0925 BTC
  ≈$4.4k——funding/earn BTC 腿缺席，余 binance 负归属独存。
- 病灶：`money_card.go` 帧查询 `channel IN ('account',
  'balance_and_position') ORDER BY ts DESC LIMIT 1`——b&p 行载荷
  无 `details` 键，unmarshal 成功+空循环+无 note → navBy 不算
  miss → 静默清零。活读腿 `v==0→continue` 同型静默。

## 判读律

- 见 nav_residual 升件**先拉同 ts 全腿透视**（venue='ledger'
  按币行 join）：低模式若=某腿数量归零/缺席=采样伪影，
  非真钱损失——**严禁调账填平**。
- 腿差指纹（`legs:-ledger/X`）只反映陈腿，量级常可忽略；
  真残差主项在 NAV 取值本身的多峰性。
- fin_pnl_bucket 全 realized 口径无未实现 MTM——持仓簿
  非稳定币时 $200 闹鬼阈低于 MTM 噪声底，慢漂残差属结构性
  预期，非异常。

## 修向（已立案移交）

帧源钉 `channel='account'`∨details 缺席走 miss 径；binance
owner=full−payable 应付>余额设防；resid 口径补 MTM 项或稳健
估计；陈腿停写。派生票号见 docs/O-99700 裁定书。
