// exec_test.go —— O-50205 锚：subscribe 钉死表三件（id+orderId+
// depositAmount——autoCompoundPlan 禁带实证）/earn redeem destAccount=
// SPOT/apiRestrictions 解析/用户数据流 listenKey 三件+事件解析双态。
package binanceexec

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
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

// 锚④：listenKey 三件——POST 取/Create+PUT 续/DELETE 关，X-MBX-APIKEY
// 头-only 无签名（query 无 signature=钉死表）。
func TestListenKeyLifecycle(t *testing.T) {
	var methods []string
	var hasSig bool
	c, srv := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method+" "+r.URL.Path)
		if strings.Contains(r.URL.RawQuery, "signature=") {
			hasSig = true
		}
		switch r.Method {
		case http.MethodPost:
			w.Write([]byte(`{"listenKey":"LK123"}`))
		case http.MethodPut:
			w.Write([]byte(`{"listenKey":"LK123"}`))
		default:
			w.Write([]byte(`{}`))
		}
	})
	defer srv.Close()
	ctx := context.Background()
	key, err := c.CreateListenKey(ctx)
	if err != nil || key != "LK123" {
		t.Fatalf("create key=%s err=%v", key, err)
	}
	if ok, err := c.KeepAliveListenKey(ctx, key); err != nil || !ok {
		t.Fatalf("keepalive ok=%v err=%v", ok, err)
	}
	if err := c.CloseListenKey(ctx, key); err != nil {
		t.Fatal(err)
	}
	if hasSig {
		t.Fatal("listenKey 族禁签名——钉死表 APIKEY 头-only")
	}
	if len(methods) != 3 {
		t.Fatalf("三件未齐: %v", methods)
	}
}

// 锚⑤：WS 事件解析双态——outboundAccountPosition(B 嵌套)与
// balanceUpdate(顶层 B)归一 StreamBalance；异事件不消费。
func TestParseStreamEvent(t *testing.T) {
	raw := json.RawMessage(`{"e":"outboundAccountPosition","E":1700000000000,"B":[{"a":"BTC","f":"0.09565103","l":"0.0"},{"a":"USDT","f":"10.5","l":"0.0"}]}`)
	ev, ok := ParseStreamEvent(raw)
	if !ok || ev.Event != "outboundAccountPosition" || len(ev.Bals) != 2 {
		t.Fatalf("outboundAccountPosition 解析败: ok=%v ev=%+v", ok, ev)
	}
	if ev.Bals[0].Asset != "BTC" || ev.Bals[0].Free != 0.09565103 {
		t.Fatalf("BTC 行=%+v", ev.Bals[0])
	}
	raw2 := json.RawMessage(`{"e":"balanceUpdate","E":1700000000001,"a":"BTC","d":"0.001","B":[{"a":"BTC","f":"0.09665103","l":"0.0"}],"T":1700000000001}`)
	ev2, ok2 := ParseStreamEvent(raw2)
	if !ok2 || len(ev2.Bals) != 1 || ev2.Bals[0].Free != 0.09665103 {
		t.Fatalf("balanceUpdate 解析败: ok=%v ev=%+v", ok2, ev2)
	}
	if _, ok3 := ParseStreamEvent(json.RawMessage(`{"e":"executionReport","i":1}`)); ok3 {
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

// 锚⑨：WS URL 钉死形（wss://stream.binance.com:9443/ws/<key>）。
func TestStreamWSURL(t *testing.T) {
	if got := StreamWSURL("LK123"); got != "wss://stream.binance.com:9443/ws/LK123" {
		t.Fatalf("ws url=%s", got)
	}
	_ = url.Values{} // url 引用保留
}
