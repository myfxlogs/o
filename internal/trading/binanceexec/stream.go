// stream.go —— 用户数据流协议面（O-50654 迁移：listenKey REST 族
// POST/PUT/DELETE /api/v3/userDataStream 已 410 日落——改 WS-API
// wss://ws-api.binance.com:443/ws-api/v3 单连接跑
// userDataStream.subscribe.signature 签名订阅（HMAC 径——
// session.logon 仅 Ed25519 我们无此 key 型；订阅随连接存活，
// 连接 24h 上限自然重连，无 listenKey 30min 续期概念）。
// 事件壳={subscriptionId,event:{...}}——内层 schema 与旧流同形，
// balanceUpdate 已改增量形 {a,d,T}（无 B 快照——消费侧增量落缓存）。
package binanceexec

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// WSAPIURL Binance 现货 WS-API 用户数据流端点（钉死表——wss 单口
// JSON-RPC 形：请求/响应同连接，事件无 id 推送帧）。
const WSAPIURL = "wss://ws-api.binance.com:443/ws-api/v3"

// wsapiRequestID 请求-响应配对 id（单订阅会话唯一即可——ns 戳）。
func wsapiRequestID() string {
	return fmt.Sprintf("o-%d", time.Now().UnixNano())
}

// wsapiSignPayload WS-API SIGNED 签名载荷（钉死表：params 除 signature
// 全量字母序 name=value& 连接，值不 URL 编码 UTF-8 原文——REST
// url.Values.Encode 径不可复用）。
func wsapiSignPayload(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+params[k])
	}
	return strings.Join(out, "&")
}

// WSAPISign HMAC-SHA256 hex（secret 自凭据——apiSecret 无他源）。
func (c *Client) WSAPISign(payload string) string {
	mac := hmac.New(sha256.New, []byte(c.creds.Secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// UserStreamSubscribeFrame userDataStream.subscribe.signature 请求帧
// （HMAC 可签径——subscribe 本体仅 Ed25519 会话用）。timestamp 取
// 构帧时刻；返回 (frameBytes, requestID) 供响应配对。
func (c *Client) UserStreamSubscribeFrame() ([]byte, string, error) {
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	params := map[string]string{
		"apiKey":     c.creds.Key,
		"timestamp":  ts,
		"recvWindow": "5000",
	}
	payload := wsapiSignPayload(params)
	params["signature"] = c.WSAPISign(payload)
	id := wsapiRequestID()
	frame, err := json.Marshal(map[string]any{
		"id":     id,
		"method": "userDataStream.subscribe.signature",
		"params": map[string]any{
			"apiKey":     c.creds.Key,
			"timestamp":  json.Number(ts),
			"recvWindow": json.Number("5000"),
			"signature":  params["signature"],
		},
	})
	if err != nil {
		return nil, "", err
	}
	return frame, id, nil
}

// WSAPIResponse WS-API 应答/错误信封（{"id","status":200,"result":{...}}
// 或 {"id","status":4xx,"error":{"code","msg"}}——订阅应答 result=
// {"subscriptionId":N}）。
// IsError status≠2xx 或 error 在场。
type WSAPIResponse struct {
	ID     string          `json:"id"`
	Status int             `json:"status"`
	Result json.RawMessage `json:"result"`
	Err    *struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	} `json:"error"`
}

// ParseWSAPIResponse 应答帧解析——事件推送帧无 id/status 字段返回
// ok=false（调用侧按事件径处理）。
func ParseWSAPIResponse(raw []byte) (*WSAPIResponse, bool) {
	var r WSAPIResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, false
	}
	if r.ID == "" && r.Status == 0 && r.Result == nil {
		return nil, false // 非应答形（事件壳/心跳）
	}
	return &r, true
}

// SubscriptionID 应答 result.subscriptionId 提取。
func (r *WSAPIResponse) SubscriptionID() (int64, error) {
	var res struct {
		SubscriptionID int64 `json:"subscriptionId"`
	}
	if err := json.Unmarshal(r.Result, &res); err != nil {
		return 0, fmt.Errorf("subscriptionId parse: %w", err)
	}
	return res.SubscriptionID, nil
}

// (r *WSAPIResponse) IsError status 非 2xx 或 error 在场。
func (r *WSAPIResponse) IsError() bool { return r.Status/100 != 2 || r.Err != nil }

// UserStreamHandshake WS 连接上跑订阅握手：发 subscribe.signature 帧→
// 读至配对 id 应答（事件/异帧跳过）→200+subscriptionId 返；ctx 超时/
// 读败/venue 拒=err。握手窗内 ReadMessage 阻塞——读协程独立径由调用
// 侧保证本函数独占 conn 读权。
func (c *Client) UserStreamHandshake(ctx context.Context, conn *websocket.Conn) (int64, error) {
	frame, id, err := c.UserStreamSubscribeFrame()
	if err != nil {
		return 0, err
	}
	if err := conn.WriteMessage(websocket.TextMessage, frame); err != nil {
		return 0, fmt.Errorf("subscribe write: %w", err)
	}
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return 0, fmt.Errorf("subscribe read: %w", err)
		}
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		resp, ok := ParseWSAPIResponse(msg)
		if !ok || resp.ID != id {
			continue // 事件帧/异 id 应答跳过（订阅未起理论上不会来事件）
		}
		if resp.IsError() {
			msg := ""
			if resp.Err != nil {
				msg = resp.Err.Msg
			}
			return 0, fmt.Errorf("subscribe status=%d %s", resp.Status, msg)
		}
		return resp.SubscriptionID()
	}
}

// StreamBalance 余额缓存行（balanceUpdate/outboundAccountPosition 归一——
// free/locked 分列；a=钱包全量，m=主钱包——主钱包为准，a 兜底）。
type StreamBalance struct {
	Asset  string
	Free   float64
	Locked float64
	At     time.Time
}

// StreamEvent 用户数据流事件（e=事件名；B=余额行/outboundAccountPosition
// 嵌套 B；balanceUpdate 增量形另载 DeltaAsset/Delta/HasDelta——消费侧
// 按 Event 分派）。
type StreamEvent struct {
	Event      string
	Bals       []StreamBalance
	DeltaAsset string
	Delta      float64
	HasDelta   bool
	Raw        json.RawMessage
}

// streamBalRow 事件内余额行（{"a":"BTC","f":"0.1","l":"0.0"}——f/l 串）。
type streamBalRow struct {
	A string `json:"a"`
	F string `json:"f"`
	L string `json:"l"`
}

// ParseStreamEvent WS-API 事件载荷解析——壳={subscriptionId,event:
// {...}} 拆壳后内层同旧 listenKey 流 schema；outboundAccountPosition
// （B 嵌套全仓余额快照）/balanceUpdate（增量形 {a,d,T}——B 旧快照形
// 兼容双吃）归一。其他事件（executionReport/listStatus/
// serverShutdown 等）返回 nil,false 不消费。
// 锚：事件名键="e" 精确取——载荷恒带 "E"=eventTime 数（json 大小写
// 不敏感匹配会互踩——struct tag 双吃=e 解析连败实证，map 精确键径）。
func ParseStreamEvent(raw json.RawMessage) (*StreamEvent, bool) {
	// WS-API 壳拆：{subscriptionId,event:{...}} 载荷取内层真事件；
	// subscriptionId 仅标识不消费。非壳载荷按原文吃（旧形兼容）。
	payload := raw
	if inner := kvInner(raw); inner != nil {
		payload = inner
	}
	var kv map[string]json.RawMessage
	if err := json.Unmarshal(payload, &kv); err != nil {
		return nil, false
	}
	eRaw, ok := kv["e"]
	if !ok {
		return nil, false
	}
	var headE string
	if err := json.Unmarshal(eRaw, &headE); err != nil || headE == "" {
		return nil, false
	}
	ev := &StreamEvent{Event: headE, Raw: raw}
	switch headE {
	case "outboundAccountPosition":
		var m struct {
			B []streamBalRow `json:"B"` // account 级全仓余额
			A []streamBalRow `json:"a"` // 部分版本资产行
		}
		if err := json.Unmarshal(payload, &m); err != nil {
			return nil, false
		}
		rows := m.B
		if len(rows) == 0 {
			rows = m.A
		}
		ev.Bals = balRowsToBalances(rows)
	case "balanceUpdate":
		var m struct {
			A string         `json:"a"`
			B []streamBalRow `json:"B"`
			D string         `json:"d"` // 增量形——余额变动额（串）
		}
		if err := json.Unmarshal(payload, &m); err != nil {
			return nil, false
		}
		ev.Bals = balRowsToBalances(m.B)
		if len(ev.Bals) == 0 && m.A != "" && m.D != "" {
			if d, err := strconv.ParseFloat(m.D, 64); err == nil {
				ev.DeltaAsset, ev.Delta, ev.HasDelta = m.A, d, true
			}
		}
	default:
		return nil, false
	}
	return ev, true
}

// kvInner 载荷若为 {subscriptionId,event:{...}} 壳返内层 JSON——
// 非壳返 nil（调用侧按原文解析）。
func kvInner(raw json.RawMessage) json.RawMessage {
	var kv map[string]json.RawMessage
	if err := json.Unmarshal(raw, &kv); err != nil {
		return nil
	}
	if ev, ok := kv["event"]; ok {
		return ev
	}
	return nil
}

func balRowsToBalances(rows []streamBalRow) []StreamBalance {
	out := make([]StreamBalance, 0, len(rows))
	for _, r := range rows {
		f, _ := strconv.ParseFloat(r.F, 64)
		l, _ := strconv.ParseFloat(r.L, 64)
		if r.A == "" {
			continue
		}
		out = append(out, StreamBalance{Asset: r.A, Free: f, Locked: l})
	}
	return out
}
