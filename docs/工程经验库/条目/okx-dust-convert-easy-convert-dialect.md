---
schema_version: 2
id: okx-dust-convert-easy-convert-dialect
kind: pitfall
risk: medium
status: verified
keywords: [okx, convert-dust, easy-convert, asset/convert, 404, 504, 歧态势, funding, trading, 尘埃核销, O-100010]
scope: [tools/dustsweep, tools/dustop, internal/trading/okxexec, OKX asset convert 面]
mech: [外部端点生灭, 歧态势]
immune_layer: [canon]
summary: OKX convert-dust-assets 2024-10-17 已下线（404）；钦定替代=Easy convert（单限5币/币额<$10/source=1|2 funding免划转直兑/proceeds恒落trading）；504 响应可已执行——先查余额/history 复验再定重发；超$10走 asset/transfer+asset/convert 两段
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: [okx-asset-funding, 协议面取证]
scenes: [尘埃核销, convert, 504歧态势]
evidence_refs:
  - type: ticket
    ref: O-100010
  - type: server_fact
    source: okx-api
    observed_at: 2026-12-10T17:08:00Z
    response_hash: ""
  - type: doc
    ref: ops_event#103668
---

## 事实/症状

O-100010③尘埃核销实测：`POST /api/v5/asset/convert-dust` 回
`{"code":404}`——该端点族（convert-dust-assets）OKX 已于
2024-10-17 下线，官方公告指引改用 Easy convert。dustsweep 旧件
自 T-0080 起即打死径。

## 根因或策略解释

- **Easy convert**：`GET /api/v5/trade/easy-convert-currency-list?source=1|2`
  （1=trading 2=funding）枚举可兑币与可兑入主流币（USDT/BTC/ETH/OKB/USDC）；
  `POST /api/v5/trade/easy-convert` body `{fromCcy:[≤5币],toCcy,source}`。
  约束：**币额<$10/币**（超限拒 59124「must be less than 10」）、
  toCcy 单选且≠fromCcy。
- **source=2 funding 直兑**：免 asset/transfer 摆渡，proceeds 恒落
  trading 户（acct=18）——2024-10 convert 改制：结算面从 funding
  迁 trading，资金源=trading 可用余额。
- **超限路径**：`/asset/transfer`（type0,from/to 6=funding/18=trading，
  clientId 幂等键）→ trading 后 `/asset/convert` 两段式
  （estimate-quote 出 quoteId 15s TTL → trade 全额）。
- **504 歧态势实证**：funding 批次 econvert 回 `http 504` 但
  venue 实际已执行（fbal/econhist 复验四币全 filled）——
  HTTP 层超时≠未执行，mutating 面遇 5xx 先查真态禁盲重发
  （同 clOrdId 歧态势律延伸到 convert 族）。
- **账行**：venue_bill sync 自动捕 type=27（convert subType 318/319）
  与 type=28（easy-convert 236/237）双腿——手工补 fin_venue_bill
  行=双计，禁止。
- TRX 级亚最小额币 easy-convert 拒 59121（额下限），属 venue
  物理不可处置托管尘，判词落账即可。

## 验证

O-100010③全程实证：trading 5 币+funding 4 币 easy-convert filled、
BTC/DOGE transfer+convert fullyFilled、savings 四币赎回 T+0 到
funding 再核销；fin_venue_bill 全腿自动在账（ops_event#103668）。
