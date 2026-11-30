// stream.go —— 用户数据流协议面（O-50205 传输纪律：余额/持仓事件走
// wss 用户数据流非轮询；listenKey 生命周期 POST/PUT/DELETE 三件——
// /api/v3/userDataStream 族只带 X-MBX-APIKEY 头不签名（钉死表）；
// WS 载荷解析 outboundAccountPosition/balanceUpdate 双事件）。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"o/internal/platform/httpread"
)

// listenKey 无签名请求（APIKEY 头-only 径——signQuery 不参与）。
func (c *Client) listenKeyDo(ctx context.Context, method, path string, params url.Values) (json.RawMessage, int, error) {
	u := c.base + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("X-MBX-APIKEY", c.creds.Key)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("httpStatusError: %w", err)
	}
	defer resp.Body.Close()
	b, err := httpread.Body(resp.Body, httpread.PublicCap)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return json.RawMessage(b), resp.StatusCode, nil
}

// CreateListenKey POST /api/v3/userDataStream——取 listenKey（60min 寿元，
// 须 30min 节拍 PUT 续期——钉死表）。
func (c *Client) CreateListenKey(ctx context.Context) (string, error) {
	b, code, err := c.listenKeyDo(ctx, http.MethodPost, "/api/v3/userDataStream", nil)
	if err != nil {
		return "", err
	}
	if code/100 != 2 {
		return "", fmt.Errorf("userDataStream create status=%d body=%s", code, string(b))
	}
	var r struct {
		ListenKey string `json:"listenKey"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.ListenKey == "" {
		return "", fmt.Errorf("listenKey parse: body=%s", string(b))
	}
	return r.ListenKey, nil
}

// KeepAliveListenKey PUT /api/v3/userDataStream?listenKey=——续期 +60min
// （30min 节拍消费点）。返回 true=续期成。
func (c *Client) KeepAliveListenKey(ctx context.Context, listenKey string) (bool, error) {
	b, code, err := c.listenKeyDo(ctx, http.MethodPut, "/api/v3/userDataStream", url.Values{"listenKey": {listenKey}})
	if err != nil {
		return false, err
	}
	if code/100 != 2 {
		return false, fmt.Errorf("userDataStream keepalive status=%d body=%s", code, string(b))
	}
	var r struct {
		ListenKey string `json:"listenKey"`
	}
	if json.Unmarshal(b, &r) == nil && r.ListenKey == "" {
		return false, fmt.Errorf("keepalive empty listenKey")
	}
	return true, nil
}

// CloseListenKey DELETE /api/v3/userDataStream?listenKey=——关流（退出径）。
func (c *Client) CloseListenKey(ctx context.Context, listenKey string) error {
	_, code, err := c.listenKeyDo(ctx, http.MethodDelete, "/api/v3/userDataStream", url.Values{"listenKey": {listenKey}})
	if err != nil {
		return err
	}
	if code/100 != 2 {
		return fmt.Errorf("userDataStream close status=%d", code)
	}
	return nil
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
// 嵌套 B；消费侧按 Event 分派）。
type StreamEvent struct {
	Event string          `json:"e"`
	Bals  []StreamBalance `json:"-"`
	Raw   json.RawMessage `json:"-"`
}

// streamBalRow 事件内余额行（{"a":"BTC","f":"0.1","l":"0.0"}——f/l 串）。
type streamBalRow struct {
	A string `json:"a"`
	F string `json:"f"`
	L string `json:"l"`
}

// ParseStreamEvent WS 载荷解析——outboundAccountPosition（B 嵌套全仓
// 余额）/balanceUpdate（顶层 B 余额行）双事件归一 StreamBalance 列；
// 其他事件（executionReport/listStatus 等）返回 nil,false 不消费。
// 锚：事件名键="e" 精确取——载荷恒带 "E"=eventTime 数（json 大小写
// 不敏感匹配会互踩——struct tag 双吃=e 解析连败实证，map 精确键径）。
func ParseStreamEvent(raw json.RawMessage) (*StreamEvent, bool) {
	var kv map[string]json.RawMessage
	if err := json.Unmarshal(raw, &kv); err != nil {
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
	head := struct{ E string }{E: headE}
	ev := &StreamEvent{Event: head.E, Raw: raw}
	switch head.E {
	case "outboundAccountPosition":
		var m struct {
			B []streamBalRow `json:"B"` // account 级全仓余额
			A []streamBalRow `json:"a"` // 部分版本资产行
		}
		if json.Unmarshal(raw, &m) != nil {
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
			C string         `json:"c"` // 余额变动币种冗余
		}
		if json.Unmarshal(raw, &m) != nil {
			return nil, false
		}
		ev.Bals = balRowsToBalances(m.B)
	default:
		return nil, false
	}
	return ev, true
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

// StreamWSURL listenKey→WS 地址（钉死 wss://stream.binance.com:9443/ws/<key>）。
func StreamWSURL(listenKey string) string {
	return "wss://stream.binance.com:9443/ws/" + url.PathEscape(listenKey)
}
