// dci_test.go —— O-49818 产品目录面方言桩测（list 信封+字段双态）。
package binanceexec

import (
	"encoding/json"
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
