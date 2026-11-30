---
schema_version: 2
id: binance-userdata-e-lowercase-event-collision
kind: pitfall
risk: high
status: observed
keywords: [binance, userDataStream, outboundAccountPosition, balanceUpdate, encoding/json, 大小写不敏感, e/E, listenKey, ws 消费]
scope: [trading/binanceexec, 用户数据流, WS 载荷解析]
summary: Binance 用户数据流载荷恒带 "e"=事件名(字符串) 与 "E"=eventTime(数字) 双键——Go encoding/json struct tag 大小写不敏感匹配双吃，json:"e" 解析连败（cannot unmarshal number）。解析事件名必须 map 精确键径。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: [okx-rest-boundary]
evidence_refs:
  - type: test
    ref: internal/trading/binanceexec/exec_test.go TestParseStreamEvent
---

# Binance 用户数据流 "e"/"E" 大小写碰撞坑

## 病灶

Binance user data stream（`wss://stream.binance.com:9443/ws/<listenKey>`）
所有事件载荷同时携带：

```json
{"e":"outboundAccountPosition","E":1700000000000,"B":[...]}
```

- `e`（小写）= 事件类型字符串
- `E`（大写）= eventTime 毫秒数

Go `encoding/json` 的 struct tag 匹配**大小写不敏感**——tag `json:"e"`
同时匹配键 `"e"` 和 `"E"`，按键序后者覆盖前者：事件名被数字 eventTime
顶掉，`cannot unmarshal number into Go struct field .E of type string`
——**每条真实载荷解析必败**（桩测带 "E" 键即现形，纯 `{"e":...}` 桩测
假绿）。

## 根修

事件名（及一切与大小写变体共存的键）用 `map[string]json.RawMessage`
精确键取，再单键 Unmarshal：

```go
var kv map[string]json.RawMessage
json.Unmarshal(raw, &kv)
eRaw, ok := kv["e"]        // 精确键——"E" 不碰
var name string
json.Unmarshal(eRaw, &name)
```

同类面：venue WS/REST 载荷凡大小写孪生键（`e`/`E`、`T`/`t` 等）皆须
map 精确键径；struct tag 只用于无孪生键的载荷段（B 行内 `a`/`f`/`l`
小写族安全——venue 不发大写变体）。

## 锚

`internal/trading/binanceexec/stream.go ParseStreamEvent`——O-50205 修法④
用户数据流消费件；桩测 `TestParseStreamEvent` 带 "E" 数键对拍。
