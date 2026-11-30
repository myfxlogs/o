// earn.go —— Simple Earn 活期族（O-50205：挖矿进账默认活期持仓——
// DCI 申购前赎回腿 redeem→SPOT；avail=spot+earn−payable 读件与赎回执行
// 同源）。方言钉：redeem destAccount='SPOT'（钉死表）；redeemAll=false
// +amount 定量赎回；成功仅=受理，到账走用户数据流 balanceUpdate 信号
// 或 redemption/history 定态核对。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// EarnPositionRow GET /sapi/v1/simple-earn/flexible/position 行
// （totalAmount=可动持仓=赎回可用上限；canRedeem 旗在案）。
type EarnPositionRow struct {
	ProductID   string  `json:"productId"`
	Asset       string  `json:"asset"`
	TotalAmount flexNum `json:"totalAmount"`
	CanRedeem   bool    `json:"canRedeem"`
	LastRedeem  flexNum `json:"lastRedeemTime"`
}

// EarnFlexiblePosition GET /sapi/v1/simple-earn/flexible/position?asset=
// （asset 空=全币——赎回腿只需 investCoin 单币）。
func (c *Client) EarnFlexiblePosition(ctx context.Context, asset string) ([]EarnPositionRow, error) {
	p := url.Values{}
	if asset != "" {
		p.Set("asset", asset)
	}
	raw, err := c.Get(ctx, "/sapi/v1/simple-earn/flexible/position", p)
	if err != nil {
		return nil, err
	}
	var env struct {
		Rows []EarnPositionRow `json:"rows"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("earn flexible position parse: %w", err)
	}
	return env.Rows, nil
}

// EarnRedeemable 单币可赎回合计（rows 求和 canRedeem 行——totalAmount
// 本即可动持仓，canRedeem=false 行不计）。
func EarnRedeemable(rows []EarnPositionRow, asset string) float64 {
	var sum float64
	for _, r := range rows {
		if r.Asset == asset && r.CanRedeem {
			sum += r.TotalAmount.Num()
		}
	}
	return sum
}

// EarnProduct GET /sapi/v1/simple-earn/flexible/list 行（productId+资产+
// latestAnnualPercentageRate 百分数——md_earn_rate venue='binance' 喂源）。
type EarnProduct struct {
	ProductID    string  `json:"productId"`
	Asset        string  `json:"asset"`
	APR          flexNum `json:"latestAnnualPercentageRate"` // 百分数（3.5=3.5%）
	CanPurchase  bool    `json:"canPurchase"`
	MinSubscribe flexNum `json:"minSubscriptionAmount"`
}

// EarnFlexibleList GET /sapi/v1/simple-earn/flexible/list?asset=&size=
// （分页 size≤100；本链只需 investCoin 单币）。
func (c *Client) EarnFlexibleList(ctx context.Context, asset string) ([]EarnProduct, error) {
	p := url.Values{"size": {"100"}}
	if asset != "" {
		p.Set("asset", asset)
	}
	raw, err := c.Get(ctx, "/sapi/v1/simple-earn/flexible/list", p)
	if err != nil {
		return nil, err
	}
	var env struct {
		Rows []EarnProduct `json:"rows"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("earn flexible list parse: %w", err)
	}
	return env.Rows, nil
}

// EarnAccount GET /sapi/v1/simple-earn/account——earn 账户开通态
// （未开=positions/list 空+account 无行——赎回前置闸）。
func (c *Client) EarnAccount(ctx context.Context) (map[string]any, error) {
	raw, err := c.Get(ctx, "/sapi/v1/simple-earn/account", nil)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("earn account parse: %w", err)
	}
	return m, nil
}

// EarnRedeem POST /sapi/v1/simple-earn/flexible/redeem——destAccount='SPOT'
// 钉死（DCI 申购吃现货余额）；redeemAll=false+amount 定量；productId
// 自 position/list 行取（单币单产品形）。返回 success+redeemId。
func (c *Client) EarnRedeem(ctx context.Context, productID string, amount float64, redeemAll bool) (string, error) {
	body := map[string]any{
		"productId":   productID,
		"redeemAll":   redeemAll,
		"destAccount": "SPOT",
	}
	if !redeemAll {
		body["amount"] = FormatAmount(amount, "8")
	}
	raw, err := c.Post(ctx, "/sapi/v1/simple-earn/flexible/redeem", nil, body)
	if err != nil {
		return "", err
	}
	var r struct {
		RedeemID flexNum `json:"redeemId"`
		Success  bool    `json:"success"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", fmt.Errorf("earn redeem parse: %w", err)
	}
	if !r.Success {
		return "", fmt.Errorf("earn redeem rejected: redeemId=%s", string(r.RedeemID))
	}
	return strings.TrimSpace(string(r.RedeemID)), nil
}

// EarnRedemptionRow GET /sapi/v1/simple-earn/flexible/redemption/history
// 行（status=COMPLETED 定态核对——redeem 歧态势查账用）。
type EarnRedemptionRow struct {
	RedeemID   flexNum `json:"redeemId"`
	Asset      string  `json:"asset"`
	Amount     flexNum `json:"amount"`
	Status     string  `json:"status"` // COMPLETED/PROCESSING/FAILED
	CreateTime flexNum `json:"createTime"`
}

// EarnRedemptionHistory GET .../redemption/history?productId=&size=。
func (c *Client) EarnRedemptionHistory(ctx context.Context, productID string) ([]EarnRedemptionRow, error) {
	p := url.Values{"size": {"20"}}
	if productID != "" {
		p.Set("productId", productID)
	}
	raw, err := c.Get(ctx, "/sapi/v1/simple-earn/flexible/redemption/history", p)
	if err != nil {
		return nil, err
	}
	var env struct {
		Rows []EarnRedemptionRow `json:"rows"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("earn redemption history parse: %w", err)
	}
	return env.Rows, nil
}
