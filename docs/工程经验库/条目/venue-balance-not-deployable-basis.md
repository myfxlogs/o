---
schema_version: 2
id: venue-balance-not-deployable-basis
kind: pitfall
risk: high
status: verified
keywords: [sizing, 备付, 可部署余额, 解锁, vesting, 挖矿, BTC, usable_frac, tier2, 超配, venue 余额语义]
scope: [internal/earn/tier_btc.go, earn tier2 sizing 面, venue 余额→可部署折算径]
mech: [口径随消费]
immune_layer: [canon, 机制防呆]
summary: venue 报告余额≠可部署余额——BTC=挖矿天然现货 1/3 周期解锁（业主情报 2026-12-08：可用≈0.034BTC 非全量 0.1028），按全量计备付=sizing 超配动用未解锁本金。通用律：任何带解锁/归属/冻结语义的资产，sizing 基数必须乘可用系数且系数有码内硬顶夹（机器可下调不可上调）；系数键缺位=fail-closed 同全键必需律。
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: commit
    ref: O-70630 usable3（fix/70630-btc-tier2）
  - type: doc
    ref: internal/earn/tier_btc.go:43（btcUsableFracCap 码内顶夹）
  - type: doc
    ref: migrations/fin_0376_earn_tier2_btc_usable.sql
---

## 坑

O-70630 BTC 本位 tier2-C 臂首版 sizing 基数=`(funding+trad 可用余)×spot`
——把 venue 报告的 BTC 总量当可部署量。业主情报纠偏：BTC 系挖矿天然
现货，**1/3 周期解锁**，全量 0.1028BTC 中可用仅≈0.034BTC。若按全量
sizing，DCD 卖 call 锁仓名义额会超出解锁量——动用未解锁本金=越红线。

## 判读

- 余额语义三分：venue 报告值（账面）/ 可用值（API avail）/ **可部署值**
  （扣解锁/归属/冻结后的真本钱）。sizing 只认第三者。
- 解锁类约束是**资产属性非配置偏好**——系数必须有码内硬顶夹
  （`btcUsableFracCap=1/3`），防配置面被误调上调；机器可下调=择时
  自裁域。
- 系数键按全键必需律 fail-closed：缺键/非正=臂停，不半配置臆算。

## 处置

`earn.tier2_btc_usable_frac`（fin_0376，默认 0.3333333333）乘进
`tier2BtcParked` 备付基数；顶夹在 `tier2BtcConfig` 载入段。
桩测 `TestTier2BtcUsableFrac` 三锚：超 cap 顶夹/下调生效/缺键停。
