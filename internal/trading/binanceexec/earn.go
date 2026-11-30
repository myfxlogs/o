// earn.go —— SAPI 活期理财持仓只读面（O-50409：simple-earn flexible
// position——资金默认躺活期，现货 Account 读不到=可动虚低；字段名
// 以生产实测为准：rows[].totalAmount/asset/canRedeem/productId 钉死，
// 与 49818 optType 纠正同纪律——先拉真响应对拍再取字段）。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// EarnPosition 活期持仓行（rows[] 元素——asset=币种、totalAmount=
// 币种总持仓 string|number 双态、canRedeem=可赎回旗、productId=产品键）。
// tierAnnualPercentageRate/latestAnnualPercentageRate 等利率字段不消费
// 不载（持仓面只取本金——利率归 earn 现率采样面管）。
type EarnPosition struct {
	Asset       string  `json:"asset"`
	TotalAmount flexNum `json:"totalAmount"`
	CanRedeem   bool    `json:"canRedeem"`
	ProductID   string  `json:"productId"`
}

// Amt 总持仓量（flexNum.Num 归一——生产实测 string 形）。
func (p EarnPosition) Amt() float64 { return p.TotalAmount.Num() }

// FlexiblePositions GET /sapi/v1/simple-earn/flexible/position?asset=
// ——asset 空=全币种（生产实测 total=87 币种行；asset=BTC 单查亦通）。
// 响应信封={"total":N,"rows":[...]}——rows 缺席=零持仓非错。
func (c *Client) FlexiblePositions(ctx context.Context, asset string) ([]EarnPosition, error) {
	params := url.Values{}
	if asset != "" {
		params.Set("asset", asset)
	}
	raw, err := c.Get(ctx, "/sapi/v1/simple-earn/flexible/position", params)
	if err != nil {
		return nil, err
	}
	var env struct {
		Rows []EarnPosition `json:"rows"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("flexible position parse: %w", err)
	}
	return env.Rows, nil
}
