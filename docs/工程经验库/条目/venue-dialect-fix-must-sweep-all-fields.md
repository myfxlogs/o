---
schema_version: 2
id: venue-dialect-fix-must-sweep-all-fields
kind: pitfall
risk: high
status: verified
keywords: [binance, 方言, string|number, flexNum, hisrec, json unmarshal, 静默死, DepositRow, DCI]
scope: [binanceexec, venue 客户端, 解析面]
mech: [mech#同名不同券]
summary: venue 数值字段 string|number 双态方言——修一个字段的解析错后必须全响应字段普查同型；单点修=下一字段连环炸。生产实证：hisrec id 钉 int64 而 venue 发 string→deposit 簿记 60s 连败 20h 零账无告警（读败只 log 下拍重试形=静默）。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: doc
    ref: "O-49274：capital.go DepositRow.ID int64→flexNum（生产日志 json: cannot unmarshal string into .0.id of type int64 连败 20h）；dci.go DCIPosition 全数值字段 flexNum 先验同型"
  - type: code
    ref: "internal/trading/binanceexec/capital.go flexNum UnmarshalJSON——string|number 双态归一先例（status/transferType 同型已收）"
---

# venue 方言修复必须全字段普查——单点修=连环炸

## 病灶形

Binance SAPI hisrec/positions 类响应的数值字段 venue 方言 **string|number
双态皆发**（`id`/`status`/`transferType`/`amount` 实测混发）。Go 侧钉
`int64`/`float64` 具体型=遇 string 即 `json: cannot unmarshal`——而簿记
巡检径的容错形态是「读败 log+下拍重试」（防炸主径设计），**解析错被
同一容错吞成永久静默**：每 60s 一拍连败 20h、入金簿记零行、无告警
（rejects 只计 scan 级败不计 parse 级——parse 败在源适配层上抛归
「读败」桶）。

O-47514 落地时 `status`/`transferType` 已用 `flexNum`（string|number
UnmarshalJSON 归一）——但 `DepositRow.ID` 漏钉 `int64`，生产首日即炸。
**同响应内已修方言的字段旁边还有未修字段**=最典型的连环坑。

## 判据挂接

- 新增/修改 venue 响应 struct 时：**同响应全部数值字段**过一遍方言
  普查——见 flexNum 先例即全用 flexNum，禁混 int64/float64/string。
- 修一处 parse 错后 grep 同包同 endpoint 族全部 struct 的 json tag
  字段类型，举一反三一次修完（hisrec DepositRow/WithdrawRow、
  dci/product positions、earn 活期持仓面皆同族）。
- 「读败只 log 下拍重试」容错形态下 parse 败=永久静默——验收须看
  **簿记行实有**非「无 error 日志」（巡检绿≠账在涨）。
- 锚测复算径=夹具双态同字段都喂（string 形+number 形各一）——单态
  夹具测不出方言洞。
