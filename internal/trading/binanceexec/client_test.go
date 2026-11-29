// client_test.go —— O-47514 锚：HMAC-SHA256 签名形+account/deposit/
// withdraw 解析（httptest 桩——真 venue 零触）。
package binanceexec

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	c := NewClient(Credentials{Key: "k", Secret: "s3cr3t"})
	c.base = srv.URL
	return c, srv
}

// 锚：X-MBX-APIKEY 头必发——缺头=venue -2014 API-key format invalid
// 拒（47514 外派漏头实证：签名对但 key 从未上路）。
func TestAPIKeyHeaderSent(t *testing.T) {
	var gotKey string
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-MBX-APIKEY")
		w.Write([]byte(`{}`))
	})
	defer srv.Close()
	if _, err := c.Get(context.Background(), "/api/v3/account", nil); err != nil {
		t.Fatal(err)
	}
	if gotKey != "k" {
		t.Fatalf("X-MBX-APIKEY 头=%q 期望 k（缺头=-2014）", gotKey)
	}
}

// 锚：签名串=排序 query+timestamp+recvWindow，HMAC-SHA256 hex——
// 重算独立径对拍（签名错=venue 401 拒，簿记面静默死）。
func TestSignQueryShape(t *testing.T) {
	var gotQuery string
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`{}`))
	})
	defer srv.Close()
	if _, err := c.Get(context.Background(), "/api/v3/account", url.Values{"coin": {"BTC"}}); err != nil {
		t.Fatal(err)
	}
	q, err := url.ParseQuery(gotQuery)
	if err != nil {
		t.Fatal(err)
	}
	sig := q.Get("signature")
	if sig == "" {
		t.Fatal("signature 缺席")
	}
	ts := q.Get("timestamp")
	if ts == "" || q.Get("recvWindow") == "" {
		t.Fatalf("timestamp/recvWindow 缺席: %s", gotQuery)
	}
	if _, err := strconv.ParseInt(ts, 10, 64); err != nil {
		t.Fatalf("timestamp 非 ms 整数: %s", ts)
	}
	// 复算锚：原始串截 &signature= 前段重签对拍（签名串=发送原文非解码重拼）。
	idx := strings.LastIndex(gotQuery, "&signature=")
	if idx < 0 {
		t.Fatal("signature 尾参缺席")
	}
	pre := gotQuery[:idx]
	mac := hmac.New(sha256.New, []byte("s3cr3t"))
	mac.Write([]byte(pre))
	want := hex.EncodeToString(mac.Sum(nil))
	if gotQuery[idx+len("&signature="):] != want {
		t.Fatalf("签名复算不符 got=%s want=%s pre=%s", gotQuery[idx+12:], want, pre)
	}
	// 时效锚：timestamp≈now。
	mts, _ := strconv.ParseInt(ts, 10, 64)
	if d := time.Since(time.UnixMilli(mts)); d < 0 || d > 30*time.Second {
		t.Fatalf("timestamp 时戳异常 drift=%v", d)
	}
}

// 锚：account 解析 free+locked 合计、零值行跳过。
func TestAccountParse(t *testing.T) {
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/account" {
			t.Errorf("path=%s", r.URL.Path)
		}
		w.Write([]byte(`{"balances":[
			{"asset":"BTC","free":"0.5","locked":"0.25"},
			{"asset":"USDT","free":"100","locked":"0"},
			{"asset":"ETH","free":"0","locked":"0"},
			{"asset":"bad","free":"x","locked":"0"}]}`))
	})
	defer srv.Close()
	m, err := c.Account(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m["BTC"] != 0.75 || m["USDT"] != 100 {
		t.Fatalf("余额解析错: %v", m)
	}
	if _, ok := m["ETH"]; ok {
		t.Fatal("零值行应跳过")
	}
	if _, ok := m["bad"]; ok {
		t.Fatal("形坏行应跳过")
	}
}

// 锚：hisrec 双态解析——amount string|number、status number、txId 空
// 回退面（ref 组装在 cmd 侧——本件只证解析不断）。
func TestDepositHistoryParse(t *testing.T) {
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "deposit/hisrec") {
			t.Errorf("path=%s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("coin") != "BTC" || q.Get("status") != "1" {
			t.Errorf("coin/status 滤参缺: %s", r.URL.RawQuery)
		}
		w.Write([]byte(`[{"id":101,"amount":"3.5","coin":"BTC","network":"BTC",
			"address":"bc1q","txId":"0xabc","insertTime":1760000000000,"status":1,"info":""},
			{"id":102,"amount":0.1,"coin":"BTC","network":"BTC","address":"",
			"txId":"","insertTime":1760000001000,"status":"1","info":"internal"}]`))
	})
	defer srv.Close()
	rows, err := c.DepositHistory(context.Background(), "BTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("行数=%d", len(rows))
	}
	a1, _ := rows[0].Amt()
	if a1 != 3.5 || rows[0].Status != "1" || rows[0].TxID != "0xabc" {
		t.Fatalf("行1解析错: %+v", rows[0])
	}
	a2, _ := rows[1].Amt()
	if a2 != 0.1 || rows[1].Status != "1" || rows[1].TxID != "" {
		t.Fatalf("行2双态解析错: %+v", rows[1])
	}
}

// 锚：venue 业务拒={code,msg} 信封→APIError 类型化（401/400 双态）。
func TestAPIErrorShape(t *testing.T) {
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"code":-2015,"msg":"Invalid API-key, IP, or permissions for action."}`))
	})
	defer srv.Close()
	_, err := c.Account(context.Background())
	if err == nil || !strings.Contains(err.Error(), "code=-2015") {
		t.Fatalf("venue 拒应带 APIError code=-2015: %v", err)
	}
}
