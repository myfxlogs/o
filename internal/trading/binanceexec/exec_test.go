// exec_test.go —— O-50205/50654 锚：subscribe 钉死表三件（id+orderId+
// depositAmount——autoCompoundPlan 禁带实证）/earn redeem destAccount=
// SPOT/apiRestrictions 解析/WS-API subscribe.signature 握手+事件壳解析。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// 锚①：subscribe 请求体=钉死表三件——多带 autoCompoundPlan=venue 方言
// 违例（2026-10-07 已撤）；id=字符串 orderId=整数 depositAmount=精度串。
func TestDCISubscribePayloadPinned(t *testing.T) {
	var body map[string]any
	var path string
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.Write([]byte(`{"purchaseStatus":"PENDING","orderId":"999"}`))
	})
	defer srv.Close()
	resp, err := c.DCISubscribe(context.Background(), "12345", 67890, "0.5")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/sapi/v1/dci/product/subscribe" {
		t.Fatalf("path=%s", path)
	}
	if _, bad := body["autoCompoundPlan"]; bad {
		t.Fatal("autoCompoundPlan 禁带实证——钉死表三件外零字段")
	}
	if body["id"] != "12345" || body["orderId"] != float64(67890) || body["depositAmount"] != "0.5" {
		t.Fatalf("钉死表三件形错: %v", body)
	}
	if resp.PurchaseStatus != "PENDING" {
		t.Fatalf("purchaseStatus=%s", resp.PurchaseStatus)
	}
}

// 锚②：earn redeem destAccount='SPOT' 钉死+redeemAll=false 定量额。
func TestEarnRedeemSpotPinned(t *testing.T) {
	var body map[string]any
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sapi/v1/simple-earn/flexible/redeem" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.Write([]byte(`{"success":true,"redeemId":"R1"}`))
	})
	defer srv.Close()
	id, err := c.EarnRedeem(context.Background(), "PID1", 0.25, false)
	if err != nil {
		t.Fatal(err)
	}
	if id != "R1" {
		t.Fatalf("redeemId=%s", id)
	}
	if body["destAccount"] != "SPOT" || body["redeemAll"] != false || body["productId"] != "PID1" {
		t.Fatalf("redeem 钉死形错: %v", body)
	}
	if _, hasAmt := body["amount"]; !hasAmt {
		t.Fatal("定量赎回 amount 缺")
	}
}

// 锚③：apiRestrictions 解析（enableSpotAndMarginTrading 旗消费面）。
func TestAPIPermissionsParse(t *testing.T) {
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sapi/v1/account/apiRestrictions" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		w.Write([]byte(`{"enableSpotAndMarginTrading":true,"enableWithdrawals":false,"permitsUniversalTransfer":true}`))
	})
	defer srv.Close()
	m, err := c.APIPermissions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m["enableSpotAndMarginTrading"] != true {
		t.Fatalf("spotMargin 旗=%v", m["enableSpotAndMarginTrading"])
	}
}

// 锚④：WS-API subscribe.signature 握手（O-50654——listenKey REST 族
// 410 日落退役）：桩服验 method/params 签名形（apiKey+recvWindow+
// timestamp 字母序 k=v& HMAC-SHA256——钉死表值不 URL 编码）→应答
// subscriptionId→事件壳帧 {subscriptionId,event:{...}} 推送解析。
func TestUserStreamHandshakeWSAPI(t *testing.T) {
	up := websocket.Upgrader{}
	var gotMethod, gotAPIKey, gotSig, gotTS string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var req struct {
			ID     string         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.Unmarshal(msg, &req); err != nil {
			return
		}
		gotMethod = req.Method
		gotAPIKey, _ = req.Params["apiKey"].(string)
		gotSig, _ = req.Params["signature"].(string)
		if ts, ok := req.Params["timestamp"].(float64); ok {
			gotTS = fmt.Sprintf("%d", int64(ts))
		}
		// 签名复算锚：apiKey=k&recvWindow=5000&timestamp=<ts> 字母序原文。
		want := NewClient(Credentials{Key: "k", Secret: "s3cr3t"}).WSAPISign(
			"apiKey=k&recvWindow=5000&timestamp=" + gotTS)
		conn.WriteMessage(websocket.TextMessage, []byte(
			fmt.Sprintf(`{"id":%q,"status":200,"result":{"subscriptionId":7}}`, req.ID)))
		if gotSig == want {
			conn.WriteMessage(websocket.TextMessage, []byte(
				`{"subscriptionId":7,"event":{"e":"outboundAccountPosition","E":1700000000000,"B":[{"a":"BTC","f":"1.5","l":"0.25"}]}}`))
		}
		time.Sleep(200 * time.Millisecond) // sched-exempt-ok：桩服收尾等待——让客户端读事件帧后连接自然断（非周期调度）
	}))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	c := NewClient(Credentials{Key: "k", Secret: "s3cr3t"})
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	subID, err := c.UserStreamHandshake(context.Background(), conn)
	if err != nil {
		t.Fatal(err)
	}
	if subID != 7 {
		t.Fatalf("subscriptionId=%d 期望 7", subID)
	}
	if gotMethod != "userDataStream.subscribe.signature" {
		t.Fatalf("method=%s", gotMethod)
	}
	if gotAPIKey != "k" {
		t.Fatalf("apiKey=%s", gotAPIKey)
	}
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, evMsg, err := conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	ev, ok := ParseStreamEvent(json.RawMessage(evMsg))
	if !ok || ev.Event != "outboundAccountPosition" || len(ev.Bals) != 1 ||
		ev.Bals[0].Asset != "BTC" || ev.Bals[0].Free != 1.5 || ev.Bals[0].Locked != 0.25 {
		t.Fatalf("事件壳解析败: ok=%v ev=%+v", ok, ev)
	}
}

// 锚⑤：WS-API 事件解析——壳形 outboundAccountPosition(B 嵌套快照)
// 与增量形 balanceUpdate({a,d,T} 无 B——HasDelta 载荷)归一；
// 旧裸形兼容双吃；异事件不消费。
func TestParseStreamEvent(t *testing.T) {
	// 壳形快照（WS-API 实载）。
	raw := json.RawMessage(`{"subscriptionId":0,"event":{"e":"outboundAccountPosition","E":1700000000000,"B":[{"a":"BTC","f":"0.09565103","l":"0.0"},{"a":"USDT","f":"10.5","l":"0.0"}]}}`)
	ev, ok := ParseStreamEvent(raw)
	if !ok || ev.Event != "outboundAccountPosition" || len(ev.Bals) != 2 {
		t.Fatalf("outboundAccountPosition 壳解析败: ok=%v ev=%+v", ok, ev)
	}
	if ev.Bals[0].Asset != "BTC" || ev.Bals[0].Free != 0.09565103 {
		t.Fatalf("BTC 行=%+v", ev.Bals[0])
	}
	// 增量形 balanceUpdate（新 schema——a/d/T 无 B 快照）。
	raw2 := json.RawMessage(`{"subscriptionId":0,"event":{"e":"balanceUpdate","E":1700000000001,"a":"BTC","d":"0.001","T":1700000000001}}`)
	ev2, ok2 := ParseStreamEvent(raw2)
	if !ok2 || !ev2.HasDelta || ev2.DeltaAsset != "BTC" || ev2.Delta != 0.001 {
		t.Fatalf("balanceUpdate 增量解析败: ok=%v ev=%+v", ok2, ev2)
	}
	// 旧裸形兼容（B 快照行仍吃——venue 方言双态防御）。
	raw3 := json.RawMessage(`{"e":"balanceUpdate","E":1700000000002,"a":"BTC","d":"0.001","B":[{"a":"BTC","f":"0.09665103","l":"0.0"}],"T":1700000000002}`)
	ev3, ok3 := ParseStreamEvent(raw3)
	if !ok3 || len(ev3.Bals) != 1 || ev3.Bals[0].Free != 0.09665103 || ev3.HasDelta {
		t.Fatalf("balanceUpdate 旧形解析败: ok=%v ev=%+v", ok3, ev3)
	}
	if _, ok4 := ParseStreamEvent(json.RawMessage(`{"event":{"e":"executionReport","i":1}}`)); ok4 {
		t.Fatal("异事件不应消费")
	}
}

// 锚⑥：FormatAmount 精度截断（purchaseDecimal 钉死——申购额宁小勿大）。
func TestFormatAmountDecimal(t *testing.T) {
	if got := FormatAmount(0.123456789, "4"); got != "0.1234" {
		t.Fatalf("截断=%s 期望 0.1234", got)
	}
	if got := FormatAmount(1.0, "8"); got != "1" {
		t.Fatalf("整形=%s 期望 1", got)
	}
	if got := FormatAmount(0.000000001, "8"); got != "0" {
		t.Fatalf("微量=%s 期望 0（钳零）", got)
	}
}

// 锚⑦：EarnRedeemable canRedeem 旗过滤（不可赎行不计入 avail 赎回腿）。
func TestEarnRedeemableFilter(t *testing.T) {
	rows := []EarnPositionRow{
		{Asset: "BTC", TotalAmount: "0.05", CanRedeem: true},
		{Asset: "BTC", TotalAmount: "0.01", CanRedeem: false},
		{Asset: "USDT", TotalAmount: "100", CanRedeem: true},
	}
	if got := EarnRedeemable(rows, "BTC"); got != 0.05 {
		t.Fatalf("BTC 可赎=%v 期望 0.05（canRedeem=false 行不计）", got)
	}
}

// 锚⑧：DCIAccounts 解析（enablePurchase 旗消费面——accounts 闸）。
func TestDCIAccountsParse(t *testing.T) {
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"list":[{"coin":"BTC","enablePurchase":true},{"coin":"ETH","enablePurchase":false}]}`))
	})
	defer srv.Close()
	rows, err := c.DCIAccounts(context.Background())
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if rows[0]["enablePurchase"] != true {
		t.Fatalf("enablePurchase=%v", rows[0]["enablePurchase"])
	}
}

// 锚⑨：WS-API 应答信封解析——订阅应答 {id,status,result} 形与
// 事件推送帧（无 id/status）区分；error 信封 IsError 判定。
func TestParseWSAPIResponse(t *testing.T) {
	resp, ok := ParseWSAPIResponse([]byte(`{"id":"o-1","status":200,"result":{"subscriptionId":3}}`))
	if !ok || resp.IsError() {
		t.Fatalf("应答解析败: %+v", resp)
	}
	if id, err := resp.SubscriptionID(); err != nil || id != 3 {
		t.Fatalf("subscriptionId=%d err=%v", id, err)
	}
	bad, ok2 := ParseWSAPIResponse([]byte(`{"id":"o-2","status":400,"error":{"code":-2015,"msg":"Invalid API-key"}}`))
	if !ok2 || !bad.IsError() {
		t.Fatalf("错误信封应判 IsError: %+v", bad)
	}
	if _, ok3 := ParseWSAPIResponse([]byte(`{"subscriptionId":0,"event":{"e":"balanceUpdate"}}`)); ok3 {
		t.Fatal("事件推送帧不应误判应答")
	}
}
