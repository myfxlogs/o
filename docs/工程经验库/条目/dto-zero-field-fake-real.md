---
schema_version: 2
id: dto-zero-field-fake-real
kind: pitfall
risk: high
status: verified
keywords: [Go零值, 字段未填充, 伪真值, denom_usd, 分母冒充, quality闸, optional缺席, 装配链全链零填充]
scope: [internal/portfolio 纯函数装配包全谱, cmd/core *_book/*_dims 装配器, 量表/note 出件面, DTO 字段生命周期审计]
summary: DTO 声明了字段但装配链全链无人写——Go 零值 0 经 Assemble→Card→量表文面出成真 0 且 quality=ok：alloc_inputs 生产首拍 net=0.001198:ret_day:13:0:q=ok（denom_usd=0 冒充真实零分母）。修法双钉——产源按 canonical 逐 unit 填真值+纯函数层 !(v>0)→NaN+quality insufficient 闸，禁 0 冒充禁 q=ok。
first_seen: 2026-12-05
last_verified: 2026-12-05
skills: []
evidence_refs:
  - type: ops_event
    ref: "alloc_inputs 量表行#59134/#59137：net=0.001198:ret_day:13:0:q=ok（denom=0∧q=ok 自相矛盾——O-60470 spec 病灶）"
  - type: doc
    ref: "internal/portfolio/allocin/allocin.go In.NetDenom:124（O-60470 前全链零填充）；cmd/core/allocin_dims.go 三族装配器均不写 NetDenom（修法前）"
  - type: server_fact
    source: postgres
    desc: "prod bot:okx:BTC-USDT 复算：13 样本日Σ在册投资均值=130.77 USD（100→300 渐扩）——真分母在源数据里，只是装配链没把它带进卡"
  - type: doc
    ref: docs/designs/allocator-inputs.md「净收益分母口径表」（O-60470 钦定补写——ret_day=样本日Σ在册资本聚类均值/R=1R USD/usd_day=1 恒等）
repro_or_symptom: "In.NetDenom 在 allocin.go:124 声明为『归一分母（可导时；NaN=不可导）』，但 ainNetFields 只返回 (mean,unit,n,state) 四元组无 denom、ainStratIn/ainBotIn/ainEarnIn 三装配器均不写 in.NetDenom——Go 零值 0 经 Assemble→Card.Net.DenomUSD→ainSeg 出成 `net=<mean>:<unit>:<n>:0:q=ok`。同理 O-54618 riskaudit 的 out.RUnit=rUnit 无条件写回致 no_runit 原子 API 出 r_unit_usd=0（复审#60205 同类残留）——声明了却没人填的 float64 字段是稳定出坑型。"
fix_and_prevention: "①产源按 canonical 逐 unit 口径填真值：ret_day=与 r_d 同批样本日Σ在册资本聚类均值（evladder.Stat.RetDenomUSD 内产，禁全窗均值充数）；R=1R USD=riskcap.ResolveRUnit 同源解析值；usd_day=1 恒等。②纯函数层钉死闸：`!(denom>0)`→NaN 归一+quality insufficient——0/NaN/负永不带 q=ok 出件，产源忘填也拦得住（belt+suspenders）。③审计纪律：DTO 新增数值字段时 grep 全链写入点——零写入点=零值冒充候选；可空列/可导字段出件前过『真值存在性』断言（>0/非空/map[ok]）。④同族先例：scan-null-kills-source-reader（可空列扫非指针型）、readface-timeout-vs-truezero-need-anchor（缺读当零）——『缺/假值冒充真值』是全仓通坑面。"
---
# DTO 字段全链未填——Go 零值 0 冒充真分母出件

（见 front matter；本条由 O-60470 allocin NetDenom 病灶触发——风险审计
r_unit_usd=0 同类残留之后的第二实例，出件面『伪真值』家族再实证。）
