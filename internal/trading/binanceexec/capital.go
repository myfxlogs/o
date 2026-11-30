// capital.go —— SAPI 资金面只读：充值史 /sapi/v1/capital/deposit/hisrec
// +出金史 /sapi/v1/capital/withdraw/history（O-47514 挖矿入金簿记源——
// f2pool→币安 BTC 地址打款全额落账，业主私下分 2/3 给合伙人；链上盯件
// 另票=证据行，本件=簿记真源 txid 可对拍）。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// flexNum 信封数值双态（status/transferType venue 方言 string|number 皆收
// ——归一 string 形不猜）。
type flexNum string

func (f *flexNum) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexNum(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexNum(n.String())
	return nil
}

// DepositRow 充值史行（hisrec 方言：status 1=Success 完成态——0=pending/
// 6=credited/7=wrong deposit/8=awaiting confirm 非完成不入账；txId 空
// =内部划转形，幂等键回退 hisrec 行 id——cmd 侧组 bill_id 前缀 bnd-）。
type DepositRow struct {
	ID         flexNum         `json:"id"` // venue 方言 string|number 双态（生产实证 string——int64 钉死=hisrec 解析连败零簿记）
	Amount     json.RawMessage `json:"amount"`
	Coin       string          `json:"coin"`
	Network    string          `json:"network"`
	Address    string          `json:"address"`
	TxID       string          `json:"txId"`
	InsertTime int64           `json:"insertTime"` // ms epoch
	Status     flexNum         `json:"status"`
	Info       string          `json:"info"`
}

// Amt 入金额（ParseF 双态——string|number 方言）。
func (r DepositRow) Amt() (float64, error) { return ParseF(r.Amount) }

// WithdrawRow 出金史行（withdraw/history 方言：status 6=Completed 完成态
// ——0 email sent/1 cancelled/2 awaiting/3 rejected/4 processing/5 failure
// 非完成不入账；transferType 0=链上/1=内部不分——出金给合伙人形态两可，
// 台账按完成态全量核销应付，目的地歧义在 reconcile 面显形不猜）。
type WithdrawRow struct {
	ID             string          `json:"id"`
	Amount         json.RawMessage `json:"amount"`
	TransactionFee json.RawMessage `json:"transactionFee"`
	Coin           string          `json:"coin"`
	Status         flexNum         `json:"status"`
	Address        string          `json:"address"`
	TxID           string          `json:"txId"`
	ApplyTime      int64           `json:"applyTime"` // ms epoch
	Network        string          `json:"network"`
	TransferType   flexNum         `json:"transferType"`
	Info           string          `json:"info"`
}

// UnmarshalJSON applyTime 方言 string|number 双态归一（生产实证 string
// ——int64 钉死=withdraw 史解析连败 roster degraded、settle 行断账
// 应付虚高；flexNum 收后回填 int64 保 cmd/core 消费面零改）。
func (r *WithdrawRow) UnmarshalJSON(b []byte) error {
	type plain WithdrawRow
	var aux struct {
		plain
		ApplyTime flexNum `json:"applyTime"`
	}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	*r = WithdrawRow(aux.plain)
	r.ApplyTime = int64(aux.ApplyTime.Num())
	return nil
}

// Amt 出金额（ParseF 双态）。
func (r WithdrawRow) Amt() (float64, error) { return ParseF(r.Amount) }

// DepositHistory GET /sapi/v1/capital/deposit/hisrec?coin=BTC&status=1
// （完成态服务端滤——status=1 Success；limit=1000 上限页，txid 幂等去重
// 在簿记侧，重扫零成本）。
func (c *Client) DepositHistory(ctx context.Context, coin string) ([]DepositRow, error) {
	raw, err := c.Get(ctx, "/sapi/v1/capital/deposit/hisrec", url.Values{
		"coin":   {coin},
		"status": {"1"},
		"limit":  {"1000"},
	})
	if err != nil {
		return nil, err
	}
	var rows []DepositRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("deposit hisrec parse: %w", err)
	}
	return rows, nil
}

// WithdrawHistory GET /sapi/v1/capital/withdraw/history?coin=BTC&status=6
// （Completed 完成态服务端滤；出金给合伙人的 2/3 划付核销应付源——
// 目的地 venue 不可分，台账按完成态全量记 settle，歧义 reconcile 显形）。
func (c *Client) WithdrawHistory(ctx context.Context, coin string) ([]WithdrawRow, error) {
	raw, err := c.Get(ctx, "/sapi/v1/capital/withdraw/history", url.Values{
		"coin":   {coin},
		"status": {"6"},
		"limit":  {"1000"},
	})
	if err != nil {
		return nil, err
	}
	var rows []WithdrawRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("withdraw history parse: %w", err)
	}
	return rows, nil
}
