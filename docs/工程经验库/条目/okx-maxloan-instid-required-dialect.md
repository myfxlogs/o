---
schema_version: 2
id: okx-maxloan-instid-required-dialect
kind: pitfall
risk: high
status: verified
keywords: [okx, max-loan, 借币额度, 50014, instId, mgnCcy, ccy-only, 方言变, margin_borrow, MaxLoanCcy]
scope: [okxexec, venue 客户端, account 面, margin 采集]
summary: OKX /account/max-loan 参数域收紧——旧 ccy-only 形恒 50014「instId can not be empty」全币跳（11-27 起 md_margin_borrow 断更根因）；旧「instId∩ccy 互斥 50024」律已废，现行必参形=ccy+instId+mgnMode+mgnCcy 共存合法；返回按 (ccy,side) 分行须取 ccy=借币币∧side=sell
first_seen: 2026-12-04
last_verified: 2026-12-04
skills: [okx-api-spec]
evidence_refs:
  - type: doc
    ref: "O-60920：prod 日志 marginCollectOnce 全 ccys 50014 跳拍；tools/maxloanprobe 真户探针矩阵实证（ccy-only 50014/instId 缺 mgnCcy 50014/-SWAP instId 51000；ccy+instId+mgnMode+mgnCcy 全参形与 multi-instId≤5 逗号形全通）"
  - type: code
    ref: "internal/trading/okxexec/margin.go MaxLoanCcy——改经 MaxLoan 全参形，instId=<ccy>-USDT，行级取 (ccy==借币币 ∧ side==sell)"
---

# OKX max-loan 方言变：ccy-only 形已死，instId 必填

## 病灶形

`GET /api/v5/account/max-loan` 旧调用面 `?ccy=X&mgnMode=cross&mgnCcy=USDT`
（ccy-only 形，O-40707 采集面落地时 venue 认此形）于 ~2026-11-27 起被
venue 收紧拒绝——**50014 Parameter instId can not be empty**，全宇宙
ccys 每拍全跳，`md_margin_borrow` 断更 8 天零告警（marginCollectOnce
读败=log+continue 容错形，同 venue-dialect-fix-must-sweep-all-fields
「读败只 log=静默」族）。

探针矩阵实证（真户只读径，2026-12-04）：

- `ccy=X` 任意单参/组合 → 恒 50014 instId 必填
- `instId=X-USDT` 无 `mgnCcy` → 50014 mgnCcy 必填（margin 模式族）
- `instId=X-USDT-SWAP` 期货键 → 51000（须现货对键）
- `ccy=X&instId=X-USDT&mgnMode=cross&mgnCcy=USDT` → 通（**ccy∩instId
  旧互斥律 50024 已废，共存合法**）
- `instId=A,B,C,D,E` ≤5 逗号多键 → 通（批量面可用）

## 判据挂接

- venue 参数「必参/互斥/条件参」律会变——**旧容错面（读败跳拍）不告警**，
  断更须靠 dsfresh 类表级鲜度网兜（O-60910 注册表在案）。
- max-loan 返回行按 `(ccy, instId, mgnMode, side)` 分行——取「借币币
  ∧ side=sell」=该币可借出额度（币本位）；首行盲取=可能拿到计价币行。
- instId 派生 `<ccy>-USDT`：币无 USDT 现货对=venue 51000，调用面按
  无借贷市跳过（fail-safe）；USDT 自身无对=恒跳可接受（借 USDT 无
  margin-short 语义）。
- 修 venue 调用面方言变后必跑真户只读探针矩阵——桩测夹具不证 venue
  参数域（okx-api-spec skill=参数字典先查面）。
