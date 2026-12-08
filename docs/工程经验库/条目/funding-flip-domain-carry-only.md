---
schema_version: 2
id: funding-flip-domain-carry-only
kind: semantic_caliber
risk: high
status: verified
keywords: [funding_flip, dir_perp_mom, fasttrack, FundingFlip, 域错位, 开平判据, 收租命题, 方向族]
scope: [internal/guard/decide.go, internal/portfolio/lifecycle/opener.go, internal/portfolio/lifecycle/openprobe.go, internal/platform/execfam/execfam.go]
summary: funding_flip 是纯收租命题族的生死判据，不是所有 perp 仓的通用硬平件——方向族/basis 的 funding 是成本或记账分量，guard 全域套用会让开仓面（未拦）与平仓面（秒平）判据分裂，测量装置开即损费并污染族证据
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: ticket
    ref: O-79253
  - type: position
    ref: fin_position#264/#275
---

## 事实/症状

fasttrack `dir_perp_mom` probe 开仓前没有 funding 寿命闸，guard 却对
所有 perp 仓先跑 `funding_flip`；当 latest funding 在开仓前已翻面时，
仓位数秒即平（仓#264/#275 实证），既不能测量方向 edge，也白付往返费。

## 根因或策略解释

同名分量在不同命题族里角色不同（decomp-rent-branch-domain-gate 同律）：
纯收租命题族（`funding-hedge`/`xvenue-carry`）里 funding 翻面=命题死亡；
方向族里 funding 是持仓成本/记账分量，方向生死归 `dirTrig`（stop/take/
TTL/信号翻面）与费用入账后的经济复盘。basis 族同理，funding 成本可被
价差收益覆盖，不能仅凭 funding 号硬平。

## 处置

- `execfam.FundingFlip` 为适用族唯一真源；当前显式裁定只含
  `funding-hedge`/`xvenue-carry`。
- `guard.evaluate`、`openLive`、`openProbe` 三口同读该注册表：
  域内开仓前 lifetimeOK 拒开、域内开仓后 funding_flip 可平；
  域外不因 funding_flip 秒平也不套 lifetimeOK。
- dir 方向族费用仍入账，生死由 dirTrig/费用后经济证据裁定；不得用
  最小持仓时间单独掩盖「开时已必平」的判据冲突。

## 反证条件

若某族提案本体即 funding 收租且收益模型不能覆盖翻面成本，应显式扩
`FundingFlip` 并同步开仓寿命判据；若方向族费用被证明应即时硬平，
须先改族命题 canon，而不是让 guard 隐式全域套用。
