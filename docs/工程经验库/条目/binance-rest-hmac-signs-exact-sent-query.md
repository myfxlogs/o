---
schema_version: 2
id: binance-rest-hmac-signs-exact-sent-query
kind: pitfall
risk: high
status: verified
keywords: [binance, HMAC-SHA256, 签名, signature, query 原文, 重编码, -2015, 401, 只读面静默死]
scope: [binanceexec, venue 客户端, 签名面]
summary: Binance REST 签名输入=发送字节原文（排序 k=v&… 原串+timestamp+recvWindow）——签名后再 url.Values.Encode 重排重编码=字节不一致→venue 401 签名拒；簿记/余额面静默死无告警。签名串与发送串必须同一变量零二次编码。
first_seen: 2026-11-29
last_verified: 2026-11-29
skills: []
evidence_refs:
  - type: doc
    ref: "O-47514 binanceexec/client.go signQuery——qs 单串先签后原样拼 URL，signature 尾参追加；client_test.go TestSignQueryShape 对 RawQuery 截 &signature= 前段独立复算 HMAC 对拍"
---

# Binance REST HMAC 签的是发送原文不是解码值

## 病灶形

Binance `X-MBX-APIKEY`+HMAC 族（`/api/v3/*`、`/sapi/v1/*`）签名规则：
`signature = HMAC_SHA256(secret, <发送的 query 串原文>)`。query 串=参数按
key 字典序 `k=v&k=v` 拼接，且 `timestamp`（ms）与 `recvWindow` 必须**先注入
再签**（签后补=签名不含它们→拒）。

经典翻车径：拿到 `url.Values` 后先 `params.Encode()` 发请求、再对**解码后
重排**的串签名——`Encode()` 的排序/百分号编码规则与手工拼接可不一致
（空格 `+` vs `%20`、`~` 转义等），签名字节≠发送字节→venue 回
`-2015 Signature for this request is not valid`。HTTP 401 包 `{code,msg}`
信封而非裸状态——若客户端只判 status 非 2xx 会把签名错当网络错，簿记面
每拍静默零账。

## 判据挂接

- 签名串与发送串同源：构造 `qs` 一次→`HMAC(qs)`→`URL=base+path+"?"+qs+"&signature="+sig`，
  禁二次 Encode/Parse 往返。
- `timestamp`/`recvWindow` 在签名前 `params.Set`（签名域含它们）。
- 锚测复算径=对**服务端收到的 `r.URL.RawQuery`** 截 `&signature=` 前段重签
  对拍——验的是线上字节非内存中间态（解码重拼测不出编码差）。
- venue 拒应 `{code,msg}` JSON 信封要先 unmarshal 再判 status——401 也常带
  业务码（-2015/-1022），裸 status 判会丢错误语义。

## 处置

O-47514 `internal/trading/binanceexec`：`signQuery` 返回 `qs+"&signature="+hex`
整串，`Get` 直接拼 URL 零重编码；`TestSignQueryShape` 以 httptest 实拍
RawQuery 前缀独立 HMAC 复算=签名正确性锚。姊妹面 `okx-post-signature-includes-body`
（OKX 签名含 body+预哈希）同族不同法——跨 venue 签名面禁凭先例移植，
各 venue 签名域以官方口径+实拍对拍定案。
