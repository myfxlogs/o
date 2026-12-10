package guard

// sizing_fee_test.go —— O-100010 基币计费现货腿平仓量净额化回归。
// 实证锚（fin_order_leg+fin_venue_bill）：OKB/SATS-USDT feeCcy=USDT
// 实收=qtyBase 全额；BTC/ETH/CORE/VVV-USDT feeCcy=基币——毛量当平仓
// 量=超卖 fee 额挪用共享池。断言：feeCcy==基币段才净额，余者零扰动。

import (
	"math"
	"testing"
)

func TestCloseWantBaseFeeNet(t *testing.T) {
	cases := []struct {
		name string
		leg  leg
		want float64
		ok   bool
	}{
		{"基币费净额", leg{inst: "ETH-USDT", szUnit: "quote", qtyBase: 0.009993, fee: -0.000009993, feeCcy: "ETH"}, 0.009983007, true},
		{"quote费零扰动", leg{inst: "OKB-USDT", szUnit: "quote", qtyBase: 0.319254, fee: -0.02448997434, feeCcy: "USDT"}, 0.319254, true},
		{"费币缺席零扰动", leg{inst: "SATS-USDT", szUnit: "quote", qtyBase: 4045427683, feeCcy: ""}, 4045427683, true},
		{"返佣为正加量", leg{inst: "BTC-USDT", szUnit: "base", sz: 0.001, fee: 0.0000001, feeCcy: "BTC"}, 0.0010001, true},
		{"sz_unit=base兜底同净额", leg{inst: "VVV-USDT", szUnit: "base", sz: 1.1989, fee: -0.0011989, feeCcy: "VVV"}, 1.1977011, true},
		{"SWAP腿不触", leg{inst: "BTC-USDT-SWAP", sz: 32, fee: -5, feeCcy: "BTC"}, 32, true},
		{"datedFUT腿不触", leg{inst: "BTC-USD-270326", szUnit: "contract", qtyBase: 3.865, fee: -0.1, feeCcy: "BTC"}, 3.865, true},
		{"异名费币不误扣", leg{inst: "ETH-USDT", szUnit: "quote", qtyBase: 1.0, fee: -0.5, feeCcy: "USDT"}, 1.0, true},
	}
	for _, c := range cases {
		got, ok := c.leg.closeWant()
		if ok != c.ok || (ok && math.Abs(got-c.want) > 1e-12) {
			t.Fatalf("%s: closeWant=%v,%v want %v,%v", c.name, got, ok, c.want, c.ok)
		}
	}
}
