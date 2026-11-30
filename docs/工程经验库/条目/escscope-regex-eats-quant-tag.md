---
schema_version: 2
id: escscope-regex-eats-quant-tag
kind: pitfall
risk: medium
status: verified
keywords: [esc_runbook_align, O-41030]
scope: [cmd/core]
summary: 对齐闸 "xxx_"+ 前缀正则不分上下文——量表态标签同形误收
  为 esc scope，改 fmt.Sprintf 构造破匹配。
source: 工单O-41030（hedge.go transport_err_{but,state}_ 态标签触发
  runbook 对齐闸红——非升件 scope 却被扫成缺判词档）
---

# "xxx_"+ 前缀拼接被 esc-scope 正则误收——量表态标签换 fmt 构造

## 病灶形

`cmd/core/esc_runbook_align_test.go` 两道正则扫全仓非测试 .go：

- `escEdgeU?\(ctx, deadSince, "...", "scope"` —— 真升件 scope 字面量
- `"([a-z_]+_)"\s*\+` —— **任何**形如 `"前缀_"+var` 的串拼接都按
  「动态尾 scope 的钦定前缀」收编，要求 runbook 判词档含此前缀

第二道正则不区分上下文——`hedgeExecRow(..., "transport_err_but_"+string(st))`
里的 `transport_err_but` 是 **ops_event 量表行的态标签**（非 escpost
升件 scope），照样被扫进 scopes 集→runbook 无档→`探针 scope 缺
runbook 判词档` 闸红。

## 修法

态标签/枚举值拼接一律 `fmt.Sprintf("prefix_%s", v)`——不产生
`"字面量_"+` 形，正则零命中。O-41030 hedge.go 两处即此改
（`transport_err_but_%s`/`transport_err_state_%s`），语义零变。

## 判据

- 写 `"xxx_"+var` 前先问：这串会不会被 esc_scope 正则当升件前缀？
  是量表/日志/注释标签→用 fmt.Sprintf；是真 escEdge 动态 scope
  →前缀必须已在 `scripts/cognition/runbook*.md` 有判词档。
- 闸红报 `缺 runbook 判词档: [xxx]` 先核该 scope 是否真升件——
  量表标签误收改码不改 runbook（runbook 义务只属认知环裁件）。
