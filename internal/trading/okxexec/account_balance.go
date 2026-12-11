package okxexec

// account_balance.go —— /account/balance 逐币明细读面（O-100003
// perfnav collector 交易户腿源）：details[] ccy/cashBal/eq/upl
// 原值串直通——权威径禁 float 往返（BalanceEquity eqUsd float
// 面只服务 boot 锚定，不适用腿级采集）。
// 语义钉死：cashBal=已结算现金（不含浮动盈亏——position 腿 MTM
// 另计 upl，两面相加=eq 不双计）；upl=该币种未实现盈亏合计
// （与 /account/positions 行 upl 同域——collector 不取此列，
// 取数仅 cashBal；upl 列留作对拍面）。

import (
	"context"
	"encoding/json"
	"fmt"
)

// BalanceDetail /account/balance details[] 单币行（字段名=venue
// 返文如实——只取 collector 消费列，余列不入结构防误用面）。
type BalanceDetail struct {
	Ccy     string `json:"ccy"`
	CashBal string `json:"cashBal"`
	Eq      string `json:"eq"`
	Upl     string `json:"upl"`
}

// AccountBalanceDetails GET /account/balance→逐币明细（交易户
// 现货+合约抵押同面——OKX 统一账户口径）。读败=err 上抛不假零。
func (c *Client) AccountBalanceDetails(ctx context.Context) ([]BalanceDetail, error) {
	raw, err := c.Get(ctx, "/api/v5/account/balance")
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Details []BalanceDetail `json:"details"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("account balance parse: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("account balance 空响应")
	}
	return rows[0].Details, nil
}
