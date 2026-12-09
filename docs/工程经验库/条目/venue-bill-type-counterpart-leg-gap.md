---
schema_version: 2
id: venue-bill-type-counterpart-leg-gap
kind: pitfall
risk: high
status: verified
keywords: [asset/bills, account_id, acct_transfer, 单边记账, 对家腿, phantom diff, mirrorBucketTransfers, 守恒闸, okx:earn, okx:trading, okx:funding, type映射, O-70690]
scope: [internal/ledger/funding, OKX /asset/bills+/account/bills, fin_cashflow 账户归户, 三桶对账]
mech: [名册盲]
immune_layer: [机制防呆]
summary: venue 内部划转账单单边记账=对账 phantom 常驻——/asset/bills type75/76/130/131 只落 okx:funding 腿，对家户（earn/trading）腿缺位；mirrorBucketTransfers 守恒闸（Σdelta≈0）遇桶外流（DCD）即拒→差永不收敛。修法=type→对家账户映射双边同簿（腿额=-bal_chg 同事务）
first_seen: 2026-12-08
last_verified: 2026-12-08
evidence_refs:
  - type: ticket
    ref: O-70690
  - type: event
    ref: ops_event#83711
  - type: doc
    ref: internal/ledger/funding/asset_bills.go
---

## 事实/症状

OKX 三笔真 DCD 成交（$450×3，2026-12-08 07:44）后对账升件：
`ledger_diff_okx_USDT` 账实差 $1042.20。账户粒度 reconview 实测：

- okx:earn USDT：账本净 8421.51 vs venue 7228.56 → **+1192.95**
- okx:trading USDT：账本净 1810.02 vs venue 1652.00 → **+158.02**
- okx:funding/dcd：diff=0（funding 腿本身记对——bal 链实证）

两户差合计 ≈ +1350.97 ≈ 三笔 type130 腿额和（450.01+450+450=1350.01）。

## 根因或策略解释

`/asset/bills`（funding 户账单）type 词典全谱（prod 实测枚举）：

| type | notes | 方向 | 旧归户 |
|---|---|---|---|
| 1/2 | Deposit/Withdrawal | 外部 | 排除（deposit/withdraw 专属径） |
| 75 | Simple Earn subscription | funding→earn | acct_transfer@okx:funding |
| 76 | Simple Earn redemption | earn→funding | acct_transfer@okx:funding |
| 130 | Received from trading | trading→funding | acct_transfer@okx:funding |
| 131 | Transferred to trading | funding→trading | acct_transfer@okx:funding |
| 160-163 | Dual Investment * | funding↔dcd | 排除（dcdrecon 订单凭据径） |
| 400 | Auto-earn interest | — | unmapped_bill |

旧码 `acctTransferTypes` 集合只产 **funding 单边腿**；对家户腿依赖
`/account/bills` type=1 sub11/12（trading 侧划转腿，raw.from/to 实证
6=Funding/18=Trading）——但 ingest.go 对 sub11/12 显式排外（「划转行
禁记账」旧裁，前提=方向不可推断；raw.from/to 字段现已实证可推断，
排外维持只因本面径已接管防双计）。earn 侧（Simple Earn）根本无账单
流——对家腿无源可依。

`mirrorBucketTransfers`（O-49025）本应按 delta=eq−net 当拍补镜像腿，
但其**守恒闸**要求 {earn,funding,trading} 组 Σdelta≈0——DCD 产品仓在
okx:dcd 户**桶外**，钱一旦流入 DCD 组和恒≠0→闸拒→真缺腿永不补。
单边记账+守恒闸结构性互斥=phantom 锁死。

## 处置

- `acctTransferTypes` 集合→`acctTransferPair` 映射表：type→对家账户
  （75/76→okx:earn、130/131→okx:trading）。
- `postPair` 同事务双腿：funding 腿 amount=bal_chg + 对家腿
  amount=-bal_chg（镜像反向，venue 实读双边守恒；单边落账不可达）。
- 未载型仍 unmapped_bill→okx:legacy（方向不可推断，禁进任何活跃户）。
- 存量纠偏：recon_adjust 按对拍行集 delta=eq−net 落账（ops_event 源行
  锚定，rebase/ops_event 先例同式）。

## 证据

- check: `go test ./internal/ledger/funding/ -run TestAssetBills`
- result: 全谱映射+双腿镜像守恒（同 source_ref Σ=0）+幂等/基线锚全绿
- ref: O-70690 / fin_venue_bill#23408163-66 / acct bill 4167911683425300481(From:Funding +452.25)/4167911683425300481(To:Funding -450)

## 反证条件

- check: 观察新 acct_transfer 双腿是否令 earn/trading 对拍 diff 收敛至容差
- falsifies_when: 双腿同簿后 diff 反而扩大=对家归属映射错误（type 词典
  归属需按 venue 新词表再裁）或 venue eq 口径不含该账户余额

## 适用边界

只覆 /asset/bills funding 户划转型（75/76/130/131）；/account/bills
sub11/12 排外维持——若未来需要 trading↔earn 直转（不经 funding）覆盖，
须另立 earn↔trading 对径（asset bills 不可见该形）。type 词典以
2026-12-08 prod 枚举为准，新 type 落 unmapped_bill fail-closed。

## 伴生量表（T-0332）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：复发观测面=recon 对拍 diff 行（ledger_diff 升件）非独立探针
