---
schema_version: 2
id: okx-order-tag-broker-domain-51000
kind: pitfall
risk: high
status: verified
keywords: [OKX tag, 51000 Parameter tag error, tradingBot grid order-algo, broker归属码, algoClOrdId, 判加拉起, 赎回簇]
scope: [internal/trading/okxgrid 拉起径, internal/trading/okxexec OKX v5 订单族]
summary: OKX 订单族 tag 参=经纪商/来源归属码域非自由标签——任意串实测 51000「Parameter tag error」连拒（"okxgrid-verdict" 连字符 50 连败实证，判加径每拍重试+launchGate 前置赎回烧钱）；正解=tag 可选参整摘不传，追溯全归 algoClOrdId/clOrdId（OKX 官方 agent-trade-kit 恒发固定 sourceTag="MCP" 佐证归属码语义）。
first_seen: 2026-11-27
last_verified: 2026-11-29
evidence_refs:
  - type: ticket
    source: 工单#45760（升件#45423/44623——bot#1 判加拉起败×50 连 http400 code51000）
  - type: code
    source: internal/trading/okxgrid/okxgrid.go Launch 请求体 + verdict.go/run.go 判加/拉起两径
  - type: doc
    source: OKX broker/connect 文档——tag=Broker/Connect 归属码字段；agent-trade-kit DEFAULT_SOURCE_TAG="MCP"
---

# OKX 订单族 tag=归属码域——任意串 51000 连拒，整摘不传

- **坑**：工单#45760。okxgrid 拉起径给 `POST /tradingBot/grid/order-algo`
  塞 `tag:"okxgrid"`/`tag:"okxgrid-verdict"` 自由串——判加径
  （verdict.go vScale）每拍重试被 venue 连拒 50 次
  `http 400 {"code":"51000","msg":"Parameter tag error"}`；每次尝试前
  launchGate/判加资金闸先 earn→trading 赎回 ~$50，败后清扫臂 2s 扫回
  earn——确定性参数错不自愈=每 5min 赎回簇烧钱+升件税（止血件
  scale_apr_min→100 闸才断环）。
- **律**：OKX 订单族 `tag` 是**经纪商/来源归属码域**（broker/connect
  文档明载「request parameter has tag 时填专属 broker code 关联订单」；
  官方 agent-trade-kit 恒发 `sourceTag="MCP"` 固定值）——非自由订单
  标签。凡无 broker 码身份的调用方：**tag 可选参整摘不传**，O 侧追溯
  全归 `algoClOrdId`/`clOrdId`（英数≤32/16 禁连字符——51000 同族
  实证）。新接 OKX 写径照此先查 tag 语义再塞值。
- **防点**：LaunchReq.Tag 字段与请求体 tag 键全摘+测试钉「body 无 tag
  键」回归断言；simgrid 仿真面同步摘存储（venue 本不校验 tag，仿真
  收 tag=假面）。
