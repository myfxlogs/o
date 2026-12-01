// dci_test.go —— O-49818 产品目录面方言桩测（list 信封+字段双态）+
// O-52057 请求参名/包络分页桩锚。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

// 生产实证方言（OCI 探针 2026-12 实拉）：id=string、apr=百分数 string、
// canPurchase=bool、时间戳=ms 数字、optionType=CALL/PUT 全称。
func TestDCIProductDialect(t *testing.T) {
	raw := `{"total":1,"list":[{
		"id":"2763978","investCoin":"BTC","exercisedCoin":"USDT",
		"strikePrice":"98000.5","duration":7,"settleDate":1767225600000,
		"purchaseEndTime":1766908800000,"createTimestamp":1766000000000,
		"canPurchase":true,"apr":"12.3456","orderId":"8257",
		"minAmount":"0.001","maxAmount":"5","optionType":"CALL",
		"purchaseDecimal":8,"isAutoCompoundEnable":false}]}`
	var env struct {
		Total int          `json:"total"`
		List  []DCIProduct `json:"list"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	if env.Total != 1 || len(env.List) != 1 {
		t.Fatalf("信封解析错: %+v", env)
	}
	p := env.List[0]
	if string(p.ID) != "2763978" || p.OptionType != "CALL" || !p.CanPurchase {
		t.Fatalf("字段方言错: %+v", p)
	}
	if p.APR.Num() != 12.3456 || p.SettleDate.Num() != 1767225600000 {
		t.Fatalf("数值双态错: apr=%v settle=%v", p.APR.Num(), p.SettleDate.Num())
	}
}

// O-52057 桩锚：发往 venue 的实参名=optionType（optType=OKX DCD 方言串面——
// OCI binance.ro 实探 -1102 Mandatory parameter 'optionType' 在案）；应答
// {total,list} 包络解+pageSize=100/pageIndex 分页收齐。
func TestDCIProductListRequestOptionType(t *testing.T) {
	var gotQueries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		gotQueries = append(gotQueries, q)
		var list string
		for i := 0; i < 100; i++ {
			if i > 0 {
				list += ","
			}
			list += fmt.Sprintf(`{"id":"pg%s-%d","optionType":"%s","canPurchase":false}`,
				q.Get("pageIndex"), i, q.Get("optionType"))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"total":100,"list":[%s]}`, list)
	}))
	defer srv.Close()
	c := NewClientWithBase(Credentials{Key: "k", Secret: "s"}, srv.URL)
	ps, err := c.DCIProductList(context.Background(), "CALL", "USDT", "BTC")
	if err != nil {
		t.Fatalf("list 调用败: %v", err)
	}
	if len(ps) != 100 {
		t.Fatalf("应收 100 行: %d", len(ps))
	}
	if len(gotQueries) != 1 {
		t.Fatalf("单页应收一发: %d 发", len(gotQueries))
	}
	q := gotQueries[0]
	if q.Get("optionType") != "CALL" {
		t.Fatalf("参名应 optionType=CALL——实发 query=%s", q.Encode())
	}
	if _, has := q["optType"]; has {
		t.Fatalf("禁发 optType 方言参（-1102 病灶）——query=%s", q.Encode())
	}
	if q.Get("exercisedCoin") != "USDT" || q.Get("investCoin") != "BTC" {
		t.Fatalf("exercised/invest 参位错: %s", q.Encode())
	}
	if q.Get("pageSize") != "100" || q.Get("pageIndex") != "1" {
		t.Fatalf("分页参缺（实探钉死 pageSize 上限 100）: %s", q.Encode())
	}
}

// 分页收齐锚：total=150>pageSize=100——pageIndex 逐页至收齐（第二页短页收摊）。
func TestDCIProductListPagination(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		pages = append(pages, q.Get("pageIndex"))
		n := 100
		if q.Get("pageIndex") == "2" {
			n = 50
		}
		var list string
		for i := 0; i < n; i++ {
			if i > 0 {
				list += ","
			}
			list += fmt.Sprintf(`{"id":"%s-%s","optionType":"CALL"}`, q.Get("pageIndex"), strconv.Itoa(i))
		}
		fmt.Fprintf(w, `{"total":150,"list":[%s]}`, list)
	}))
	defer srv.Close()
	c := NewClientWithBase(Credentials{Key: "k", Secret: "s"}, srv.URL)
	ps, err := c.DCIProductList(context.Background(), "CALL", "USDT", "BTC")
	if err != nil {
		t.Fatalf("分页调用败: %v", err)
	}
	if len(ps) != 150 {
		t.Fatalf("应收齐 150 行: %d", len(ps))
	}
	if len(pages) != 2 || pages[0] != "1" || pages[1] != "2" {
		t.Fatalf("应逐页 pageIndex=1,2: %v", pages)
	}
	if string(ps[149].ID) != "2-49" {
		t.Fatalf("末行应第二页末件: %s", ps[149].ID)
	}
}

// WithdrawRow applyTime string 方言归一（生产实证 string——int64 钉死
// 连败根修锚：settle 行断账→应付虚高→avail 链输入失真）。
func TestWithdrawRowApplyTimeDialect(t *testing.T) {
	for _, tc := range []string{
		`{"id":"w1","amount":"0.01","coin":"BTC","status":"6","applyTime":"1767225600000"}`,
		`{"id":"w2","amount":"0.02","coin":"BTC","status":"6","applyTime":1767225600000}`,
	} {
		var r WithdrawRow
		if err := json.Unmarshal([]byte(tc), &r); err != nil {
			t.Fatalf("方言解析败 %s: %v", tc, err)
		}
		if r.ApplyTime != 1767225600000 {
			t.Fatalf("applyTime 归一错: %d", r.ApplyTime)
		}
	}
}
