---
schema_version: 2
id: hedge-leg-attribution-gap-pnl-distortion
kind: pitfall
risk: high
status: verified
keywords: [pnl_net, position_ref, 对冲, funding-hedge, 归因, 跨腿配对, 复盘, 净额失真]
scope: [fin_pnl_net, fin_cashflow, fin_position, 对冲族仓位盈亏判读, 复盘器]
mech: [口径随消费]
immune_layer: [canon, 机制防呆]
summary: 对冲族仓位（funding-hedge/xvenue-carry 双腿形）的 fin_pnl_net 净额可被未配对现金流腿污染——现货腿 position_ref 归属缺失时 spot_buy 在册而 spot_sell 落 NULL-ref，单仓净额虚增亏损量级（实证 pos86 记 -24.44 实≈-0.2）。通用律：判读对冲族仓位盈亏前必须先按 venue/ccy/时间窗配对查 NULL-ref 反向腿，配对不齐=账不全只判疑不判罪。
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: commit
    ref: O-70780（feat/o70780-replay——replay_judge.go hedge_unpaired 判词）
  - type: doc
    ref: fin_pnl_net pos86 实测（spot_buy -24.29 在册+spot_sell 24.24 NULL-ref）
---

## 坑

fin_pnl_net 视图按 `position_ref` 归集仓位盈亏。对冲族仓位的
现货腿（spot_buy/spot_sell）跨仓归因存在缺口：买腿挂
position_ref 入册，卖腿在部分路径落 `position_ref=NULL`——
视图 NULL-ref 现货腿排除判据（fin_0236/fin_0300 配对豁免）
只豁免「±120s 同币种反向在册仓腿」形，落在窗外/形不配的
腿仍 NULL。

实证（2026-12-08 复盘扫 30d）：funding-hedge 仓 pos86 记
net=-24.44（spot_buy -24.29+trade_pnl -0.14+fee），但同窗
存在 NULL-ref spot_sell +24.24——配对后真实净额≈-0.2，
「-24 亏损」系归因缺口假象。若复盘/对账/策略归因径直接
采信单仓净额=冤案判错+假亏损账。

## 判读

- 单腿形仓位（dir_perp_mom 等）pnl_net 全归集无此坑；坑专属
  双腿/篮子形（direction 含 perp×spot/cfd 对、template 名
  含 hedge）——判读前先判形。
- 配对查法：同 venue+ccy、kind 反向（buy↔sell）、金额近等、
  occurred_at 邻近窗内 NULL-ref 行——配上=腿归属缺口实锤，
  配不上=真单边暴露另案论。
- 修向分层：归因侧补 position_ref 回填=根修（另案）；判读侧
  先判形后配对=防呆（本案 replay_judge.go hedge_unpaired
  判词——买卖腿数不等即账疑不判罪）。

## 处置

复盘器（O-70780）判序把「对冲腿失对」置于净额判据之前：
`isHedgeTmpl∧spot_buys≠spot_sells→hedge_unpaired` 先判账
不判对错，聚类落 fin_eng_lesson pending 签名
`replay:hedge_unpaired:<template>`——假亏损不冤案、归因缺口
升裁定流。消费面通用律：凡读 fin_pnl_net 单仓净额判对错的径
（复盘/对账/策略归因/量表），对冲族先走配对检查。
