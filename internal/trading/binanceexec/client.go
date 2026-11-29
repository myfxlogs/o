// Package binanceexec —— Binance spot 只读面最小钱径件（O-47514：挖矿入金
// 簿记正道——凭据向导受理+充值史读+入金簿记+BTC 余额进 NAV；只读面禁
// 交易/下单/划转）。纪律同 okxexec：凭据只自 app_secrets 密文列解；
// h1 钉死传输（h2 感染病灶同律）；HMAC-SHA256 签名（query+timestamp）。
package binanceexec

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"o/internal/platform/httpread"
	"o/internal/platform/signutil"
)

const BaseURL = "https://api.binance.com"

// Credentials Binance key 两件套（api_key/api_secret——无 passphrase，
// O-47514 钦定只读 Enable Reading 面）。
type Credentials = signutil.Credentials

// Client Binance 私有 REST 只读客户端。
type Client struct {
	creds Credentials
	base  string
	hc    *http.Client
}

// NewClient h1 钉死 transport（NextProtos/TLSNextProto 双钉同 okxexec 律）。
func NewClient(creds Credentials) *Client {
	d := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{
		TLSClientConfig:   &tls.Config{NextProtos: []string{"http/1.1"}},
		TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
		ForceAttemptHTTP2: false,
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.DialContext(ctx, network, addr)
		},
	}
	return &Client{creds: creds, base: BaseURL,
		hc: &http.Client{Transport: tr, Timeout: 15 * time.Second}}
}

// APIError venue 业务拒（{code,msg} 信封——HTTP 非 2xx 亦走此形）。
type APIError struct {
	Code int
	Msg  string
}

func (e *APIError) Error() string { return fmt.Sprintf("binance code=%d %s", e.Code, e.Msg) }

// signQuery 参数排序+timestamp+HMAC-SHA256 hex（Binance 口径——签名串=全
// query 原文含 timestamp，不含 signature 本体）。
func (c *Client) signQuery(params url.Values) string {
	params.Set("timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
	params.Set("recvWindow", "5000")
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var kv []string
	for _, k := range keys {
		kv = append(kv, k+"="+params.Get(k))
	}
	qs := strings.Join(kv, "&")
	mac := hmac.New(sha256.New, []byte(c.creds.Secret))
	mac.Write([]byte(qs))
	return qs + "&signature=" + hex.EncodeToString(mac.Sum(nil))
}

// Get 签名 GET（只读面唯一径——path 不带 query，params 走 Values 签名）。
func (c *Client) Get(ctx context.Context, path string, params url.Values) (json.RawMessage, error) {
	if params == nil {
		params = url.Values{}
	}
	u := c.base + path + "?" + c.signQuery(params)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-MBX-APIKEY", c.creds.Key)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("httpStatusError: %w", err)
	}
	defer resp.Body.Close()
	b, err := httpread.Body(resp.Body, httpread.PublicCap)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		var ae struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if json.Unmarshal(b, &ae) == nil && ae.Msg != "" {
			return nil, &APIError{Code: ae.Code, Msg: ae.Msg}
		}
		return nil, fmt.Errorf("httpStatusError: status=%d body=%s", resp.StatusCode, string(b))
	}
	return json.RawMessage(b), nil
}

// ParseF venue 数值串/数双态解析（amount/insertTime 方言兼容）。
func ParseF(raw json.RawMessage) (float64, error) {
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return 0, err
	}
	return strconv.ParseFloat(s, 64)
}
