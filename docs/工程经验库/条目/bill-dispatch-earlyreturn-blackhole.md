---
schema_version: 2
id: bill-dispatch-earlyreturn-blackhole
kind: pitfall
risk: high
status: verified
keywords: [bill投影, dispatch早退, spotLike, '!spotLike闸', unmapped_bill, type27, asset/convert, subType318, subType319, 静默黑洞, kids=0, phantom diff, O-100003, 增补①]
scope: [internal/ledger/funding, OKX /account/bills 投影 dispatch, fin_venue_bill→fin_cashflow, 新 venue 账单类型首案]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 账单投影 dispatch 的实例域早退闸（!spotLike）把「域内但子型未映射」的行整体静默吞掉——venue 新账单类型（type27 convert）首案即永久投影缺席（源行在 kids=0），残差守恒兜底形同虚设；修法=早退闸只挡已显式排除的子型，未映射残差一律落 unmapped_bill 待归因
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
scenes: []
evidence_refs:
  - type: ticket
    ref: O-100003 CTO增补①（2026-12-10T18:15Z spec更新）
  - type: server_fact
    source: postgres
    query: SELECT v.inst_type,v.sub_type,count(*) FROM fin_venue_bill v WHERE NOT EXISTS(SELECT 1 FROM fin_cashflow c WHERE c.source_table='fin_venue_bill' AND c.source_ref=v.id) GROUP BY 1,2
    observed_at: 2026-12-10T18:30:00Z
    server_revision: ""
    response_hash: ""
  - type: doc
    ref: internal/ledger/funding/ingest.go
---

## 事实/症状

OKX `POST /api/v5/asset/convert`（标准币币兑换，type27，instType=SPOT，
subType 318=兑入/319=兑出）2026-12-10 系统史首次真实发生（BTC/DOGE
核销径）。`fin_venue_bill` 源行 4 条全留档，但 `fin_cashflow` 投影
kids=0——**永久黑洞非延迟**：COS 复验 type28 easy-convert 24/24 全
投影而 type27 0/4、type1 划转 0/10 全缺席。17:33 对账 recon 因此
出 BTC phantom +0.00076211、USDT ledger short 50.28 假差。

## 根因或策略解释

`projectBill`（internal/ledger/funding/ingest.go）dispatch 结构：

1. `spotLike := InstType=="SPOT"||"MARGIN"`；spotLike 且 subType∈{1,2}
   → 早退走 spotQuote 专径；
2. 未映射子型走到末尾残差守恒行（升件#14671：`rem=balChg-covered`
   ≠0 → 落 `unmapped_bill` 待归因）；
3. **但残差行带 `!spotLike` 闸**——spotLike 域内 subType∉{1,2} 的行
   被该闸整体阻断，既不投专径也不落残差=静默丢账。

闸本意是防 spot 域行误入衍生品残差域（fee/pnl 分量语义不同），
但实现粒度错了：它挡的是「实例域」不是「已显式排除的子型」——
新 venue 账单类型只要落在 SPOT/MARGIN instType 下且 subType 不在
{1,2} 词表，dispatch 无任何告警路径，黑洞成立。

## 处置

拆 `!spotLike` 闸：能走到残差守恒行的 spotLike 行必然
subType∉{1,2}（{1,2} 已在上方早退），放行=unmapped_bill 记账
（adjustment 待归因）非静默丢账。同轮定谳 type1 sub11/12 划转：
funding 侧 `postPair` 双腿已簿 acctTransferPair（O-70690），
trading 侧单侧抑制=正确防双计，排除维持。

回填半径实测（修复前 census）：全库 SPOT/MARGIN kidless 未映射
子型仅 6 行——本次 convert 4 行 + 2026-11-25 MARGIN sub306/308
两行同病灶历史案；无洪泛险，`ReprojectMissing` 日扫自然愈合。

回归锚：`TestProjectBillSpotConvertNoBlackhole`——convert 三腿→
unmapped_bill、type1 划转两腿零投影双断言（PG 实证）。

## 证据

- check: `SELECT count(*) FROM fin_cashflow c JOIN fin_venue_bill b ON c.source_ref=b.id WHERE b.inst_type='SPOT' AND b.sub_type IN ('318','319')`
- result: 修复前 0 行（黑洞实证）；修复后 ReprojectMissing 愈合
- ref: ops_event COS急报+CTO复验（type27=0/4 vs type28=24/24）

## 反证条件

- check: venue 出现 SPOT/MARGIN 域新 subType 且 dispatch 显式映射
  专径——若专径覆盖则残差行不可达，本条目「早退闸=黑洞」论断
  仅约束「无专径映射」子型。
- falsifies_when: 发现残差守恒行另有未审计的上游排除闸使本修法
  仍有静默面。

## 适用边界

仅约束「投影 dispatch 末尾残差守恒」语义：未映射≠丢弃，必须有
可见记账行（unmapped_bill 或显式排除注释+对家腿出处）。新 venue
账单类型首案（system 史首次发生）必查全 dispatch 面——词表盲区
是常态非异常。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：投影缺席无对应 gauges.tsv 谱系类——黑洞
  检测面=census SQL 见上「证据」节，候选 gauge=venue_bill kidless
  census 差分，暂归 recon phantom diff 间接覆盖）
