// dci.go —— SAPI 双币赢（Dual Investment）持仓只读面（O-49274：
// GET /sapi/v1/dci/product/positions——业主手动押注结算承接簿记源；
// positions 无结算额字段——本金+息拆分由簿记侧按 strike/fixing 推导，
// venue 原值全载凭据 intent 可溯）。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// DCIPosition 双币赢持仓行（positions 方言：purchaseStatus 七态——
// PENDING/PURCHASE_SUCCESS/SETTLING=资金锁仓在持；SETTLED=结算毕；
// PURCHASE_FAIL=申购失败；REFUNDING/REFUND_SUCCESS=退款链）。
// 数值字段 venue 方言 string|number 双态（flexNum 归一）。
type DCIPosition struct {
	ID               flexNum `json:"id"`
	InvestCoin       string  `json:"investCoin"`    // 申购币（deposit currency）
	ExercisedCoin    string  `json:"exercisedCoin"` // 备兑币（alternate currency）
	SubscriptionAmt  flexNum `json:"subscriptionAmount"`
	StrikePrice      flexNum `json:"strikePrice"`
	Duration         flexNum `json:"duration"` // 天
	SettleDate       flexNum `json:"settleDate"`
	PurchaseStatus   string  `json:"purchaseStatus"`
	APR              flexNum `json:"apr"` // 年化小数（0.0365=3.65%）
	OrderID          flexNum `json:"orderId"`
	PurchaseEndTime  flexNum `json:"purchaseEndTime"` // ms epoch
	OptionType       string  `json:"optionType"`      // CALL=Sell High / PUT=Buy Low
	AutoCompoundPlan string  `json:"autoCompoundPlan"`
}

// Num flexNum→float64。
func (f flexNum) Num() float64 {
	v, _ := strconv.ParseFloat(string(f), 64)
	return v
}

// DCIProduct 双币赢产品目录行（GET /sapi/v1/dci/product/list——可申购
// 产品宇宙，与 positions 持仓面不同族：list 供评估臂扫货，positions 供
// 结算承接簿记）。apr 方言=百分数串（"2.8853"=2.8853%——与 positions
// 行注记的年化小数口径不同，消费侧换算按本字段为准）；optionType=
// CALL/PUT 全称；canPurchase=venue 实时可申购旗。
type DCIProduct struct {
	ID              flexNum `json:"id"`
	InvestCoin      string  `json:"investCoin"`    // 申购币（CALL=备兑币/exercised 侧定价标的换出）
	ExercisedCoin   string  `json:"exercisedCoin"` // 备兑币
	StrikePrice     flexNum `json:"strikePrice"`
	Duration        flexNum `json:"duration"`        // 天
	SettleDate      flexNum `json:"settleDate"`      // ms epoch 结算日
	PurchaseEndTime flexNum `json:"purchaseEndTime"` // ms epoch 申购截止
	CreateTimestamp flexNum `json:"createTimestamp"` // ms epoch 上架
	APR             flexNum `json:"apr"`             // 百分数（2.8853=2.8853%）
	OrderID         flexNum `json:"orderId"`
	MinAmount       flexNum `json:"minAmount"`
	MaxAmount       flexNum `json:"maxAmount"`
	OptionType      string  `json:"optionType"` // CALL/PUT
	CanPurchase     bool    `json:"canPurchase"`
	PurchaseDecimal flexNum `json:"purchaseDecimal"`
}

// DCIProductList GET /sapi/v1/dci/product/list?optionType=&exercisedCoin=&
// investCoin=（O-49818 BTC 挖矿收益臂扫货面——签名只读，IP 白名单约束
// 下仅 sg 源可达；pageSize 上限 100 翻页至 total 收齐）。
// O-52057：参数名=optionType——optType=OKX DCD 方言串面，实探 -1102
// Mandatory parameter 'optionType'（两键 binance.ro 只读凭据 OCI 实拉）。
func (c *Client) DCIProductList(ctx context.Context, optionType, exercisedCoin, investCoin string) ([]DCIProduct, error) {
	var out []DCIProduct
	for page := 1; page <= 50; page++ { // 50 页封顶=5000 行（total 漂移防死循环——实探 total≈500 档）
		raw, err := c.Get(ctx, "/sapi/v1/dci/product/list", url.Values{
			"optionType":    {optionType},
			"exercisedCoin": {exercisedCoin},
			"investCoin":    {investCoin},
			"pageSize":      {"100"},
			"pageIndex":     {strconv.Itoa(page)},
		})
		if err != nil {
			return nil, err
		}
		var env struct {
			Total int          `json:"total"`
			List  []DCIProduct `json:"list"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, fmt.Errorf("dci product list parse: %w", err)
		}
		out = append(out, env.List...)
		if len(out) >= env.Total || len(env.List) == 0 {
			return out, nil
		}
	}
	return out, nil // 50 页封顶触达——截断全集如实返（total 漂非常态）
}

// DCIPositions GET /sapi/v1/dci/product/positions（status 缺省=全态——
// 结算承接须见全生命周期；pageSize=100 单页上限内——持仓面量级小）。
func (c *Client) DCIPositions(ctx context.Context) ([]DCIPosition, error) {
	raw, err := c.Get(ctx, "/sapi/v1/dci/product/positions", url.Values{
		"pageSize":  {"100"},
		"pageIndex": {"1"},
	})
	if err != nil {
		return nil, err
	}
	var env struct {
		List []DCIPosition `json:"list"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("dci positions parse: %w", err)
	}
	return env.List, nil
}
