package okxexec

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// T-0059 锚①：fmtAmt 全额划拨语义=floor（向下截断 8 位）——禁四舍五入。
// $75.93 实证：75.92713387720735 第 9 位=7，Round 进位→请求额比实余大 2.8e-9
// →58350 Insufficient balance→死锁环。
func TestFmtAmtFloors(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want string
	}{
		{75.92713387720735, "75.92713387"}, // 实证案值（Round 会得 75.92713388）
		{75.92713385, "75.92713385"},       // 8 位整——原样
		{0.000000019, "0.00000001"},        // 第 9 位截——1e-8 ≤ 输入（floor 铁律）
		{1.999999999, "1.99999999"},        // 第 9 位=9 亦截断
		{10, "10"},
	} {
		got := fmtAmt(tc.in)
		if got != tc.want {
			t.Fatalf("fmtAmt(%v)=%q want %q", tc.in, got, tc.want)
		}
		if v := parseF(got); v > tc.in+1e-12 {
			t.Fatalf("floor 铁律违例: fmtAmt(%v)=%v > 输入", tc.in, v)
		}
	}
}

// O-100003 B1：LendingHistory 行解析+查询参组装（借出小时证据单元——
// amt/earnings/rate 保 string 原样防精度损，ts ms→TsMs）。
func TestLendingHistoryParsesRows(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":"0","msg":"","data":[
			{"ccy":"USDT","amt":"7301.194545248481236","earnings":"0.01409813","rate":"0.0199","ts":"1796886251000"},
			{"ccy":"BTC","amt":"0.00004302","earnings":"0.00001822","rate":"0.001","ts":"1796882729000"}]}`)
	}))
	defer srv.Close()
	c := NewClient(Credentials{Key: "k", Secret: "s", Passphrase: "p"}, false)
	c.base = srv.URL
	rows, err := c.LendingHistory(context.Background(), "USDT", 1796800000000, 1796900000000, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	if rows[0].Ccy != "USDT" || rows[0].Amt != "7301.194545248481236" || rows[0].TsMs != 1796886251000 {
		t.Fatalf("row0=%+v", rows[0])
	}
	if rows[1].Ccy != "BTC" || rows[1].Earnings != "0.00001822" {
		t.Fatalf("row1=%+v", rows[1])
	}
	for _, want := range []string{"ccy=USDT", "after=1796800000000", "before=1796900000000", "limit=50"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("query 缺 %s: %s", want, gotQuery)
		}
	}
}

// 空参径：ccy 空/after=before=0/limit=0 → 全币近一月默认100。
func TestLendingHistoryDefaults(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		fmt.Fprint(w, `{"code":"0","msg":"","data":[]}`)
	}))
	defer srv.Close()
	c := NewClient(Credentials{Key: "k", Secret: "s", Passphrase: "p"}, false)
	c.base = srv.URL
	if _, err := c.LendingHistory(context.Background(), "", 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotQuery, "ccy=") || strings.Contains(gotQuery, "after=") || strings.Contains(gotQuery, "before=") {
		t.Fatalf("空参不应出现在 query: %s", gotQuery)
	}
	if !strings.Contains(gotQuery, "limit=100") {
		t.Fatalf("默认 limit=100 缺: %s", gotQuery)
	}
}
