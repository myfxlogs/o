// binance_dci_test.go —— O-49274 锚测：DCI 结算推导纯函数面
// （行权判定/币对定价候选/在持态分类——簿记写径由 Scan 级测覆盖）。
package funding

import "testing"

// TestDCIExercised 行权判定锚：CALL=fixing≥strike Sell High；
// PUT=fixing≤strike Buy Low（Binance DCI 钉口径）。
func TestDCIExercised(t *testing.T) {
	cases := []struct {
		opt    string
		strike float64
		fixing float64
		want   bool
	}{
		{"CALL", 100000, 105000, true}, // 涨过行权价=卖高成交
		{"CALL", 100000, 95000, false}, // 未过=不行权拿回币+息
		{"CALL", 100000, 100000, true}, // 平值=≥ 行权（钉口径）
		{"PUT", 100000, 95000, true},   // 跌破=买低成交
		{"PUT", 100000, 105000, false}, // 未破=不行权
		{"PUT", 100000, 100000, true},  // 平值=≤ 行权
	}
	for _, c := range cases {
		if got := dciExercised(c.opt, c.strike, c.fixing); got != c.want {
			t.Errorf("%s strike=%v fixing=%v: got %v want %v",
				c.opt, c.strike, c.fixing, got, c.want)
		}
	}
}

// TestDCIPairCandidates 币对定价候选锚：稳定币侧归一 USDT 族——
// 双稳币/双非稳币=空集 fail-closed 不臆造汇率。
func TestDCIPairCandidates(t *testing.T) {
	cases := []struct {
		invest, exercised string
		want              []string
	}{
		{"USDT", "BTC", []string{"BTC-USDT", "BTC-USDT-SWAP", "BTC-USD"}},
		{"BTC", "USDT", []string{"BTC-USDT", "BTC-USDT-SWAP", "BTC-USD"}},
		{"USD", "ETH", []string{"ETH-USDT", "ETH-USDT-SWAP", "ETH-USD"}},
		{"USDT", "USDC", nil}, // 双稳币——strike=1 无需定价但面拒
		{"BTC", "ETH", nil},   // 双非稳币——无法单对定价
		{"", "BTC", nil},      // invest 缺席=双非稳币同型拒
	}
	for _, c := range cases {
		got := dciPairCandidates(c.invest, c.exercised)
		if len(got) != len(c.want) {
			t.Errorf("%s/%s: got %v want %v", c.invest, c.exercised, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s/%s[%d]: got %s want %s", c.invest, c.exercised, i, got[i], c.want[i])
			}
		}
	}
}

// TestDCIInFlight 在持态分类锚：PENDING/PURCHASE_SUCCESS/SETTLING=
// 资金锁仓该簿；SETTLED/REFUND_*/PURCHASE_FAIL 另径。
func TestDCIInFlight(t *testing.T) {
	for _, st := range []string{"PENDING", "PURCHASE_SUCCESS", "SETTLING"} {
		if !dciInFlight(st) {
			t.Errorf("%s 应在持", st)
		}
	}
	for _, st := range []string{"SETTLED", "REFUND_SUCCESS", "REFUNDING", "PURCHASE_FAIL", ""} {
		if dciInFlight(st) {
			t.Errorf("%s 不应在持", st)
		}
	}
}
