---
schema_version: 2
id: earn-principal-moves-booked-by-mirror-not-bills
kind: pitfall
risk: high
status: verified
keywords: [bucket_mirror, acct_transfer, earn申赎, asset_bills, okx:earn, okx:trading, 双计, O-49338, O-49025, O-46391]
scope: [internal/ledger, internal/ledger/funding, OKX资金面簿记]
summary: OKX Earn 申赎链外跳腿（earn 侧本金±/trading 侧∓）无专属
  簿记面——asset_bills 只簿 funding 户过路 ±对，earn_in/out 被 net
  排除；bucket_mirror 搬移腿即本金移动正簿。勿在 bills 侧补「精确
  外跳腿」——镜像拍与 bills 拍异步必双计 churn，镜像收敛式幂等是
  唯一健壮单机制。
date: 2026-11-30
source: 工单O-49338（桶镜像「零腿」诊断实证——earn 差定性=真金赎回链非口径差）
---

# Earn 本金移动的簿记真相：三层账各管一段，外跳腿归镜像

**结构**（OKX USDT earn→funding→trading 申赎链三段）：

| 段 | venue 实况 | 簿记面 |
|---|---|---|
| 申购 trading→funding→earn | type130(+funding)/type75(−funding 付 earn) | asset_bills 只簿 `acct_transfer@okx:funding` ±对（资金户净额=0 过路） |
| 赎回 earn→funding→trading | type76(+funding)/type131(−funding 付 trading) | 同上——**earn 侧 −X 与 trading 侧 +X 两端无任何专属腿** |
| 桶差吸收 | savings amt/交易户 eq 当拍动 | `bucket_mirror` 搬移腿=唯一簿记（O-49025） |

**实证**（O-49338 诊断窗）：部署后首拍 earn eq 8336.01 vs 账净
8898.53→腿 −562.52；trading eq 1083.50 vs 账净 518.96→腿 +564.54；
守恒（净 +2.02≈息+噪声）。ab- bills 实证申赎链活跃：11-27 申购
452.25+404.50、11-25/26 赎回 1502.5、±50.25 台阶连发——**差=真金
本金移动累积缺口非口径差非损**。DCD 假设证伪：dcd 簿记归 `okx:dcd`
户（fin_0258 触发器），不入 okx:earn 桶。

**禁反向「修」**：见 earn/trading 桶差想在 asset_bills 侧补「精确外跳
腿」（type75→earn+/trading−、type76→earn−/trading+）——**会双计**。
镜像拍与 bills 拍异步：venue 实读先动→镜像先簿→bills 后簿同向腿
→账净击穿 venue→下拍镜像反向腿回补=每链三行腿 churn。镜像收敛式
幂等（腿落→net=eq→delta≈0 自止）是唯一健壮单机制——差即簿不问
链因，任何搬移源（申赎/DCD/手动划转/venue 读毛刺）同法自愈。

**读账注记**：fin_cashflow 见 `acct_transfer@okx:earn/okx:trading`
大额腿=镜像吸收的真实本金移动（赎回为主方向），非异常非双计——
对家桶同拍反向腿成对出现即链证（earn−/trading+ =赎回落地；
earn+/trading− =申购划出）。funding 桶 ±对腿=asset_bills 过路簿记
（净额恒 0），两机制同账不冲突。
