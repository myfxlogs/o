// perfnav_reads.go —— O-100003 B1 perfnav venue 活读束：okcli
// 在场装配的逐币原值读件（cashBal/bal/amt venue 串直通——权威径
// 禁 float 往返；fundingLive/earnLive float 面只服务卡面不适用
// 腿级采集）。成员 nil=该族读件缺席→对应账户 MissingLeg 显式列。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"o/internal/ledger/perfnav"
	"o/internal/trading/okxexec"
)

type perfnavReads struct {
	tradingBal func(ctx context.Context) ([]okxexec.BalanceDetail, error)
	fundingBal func(ctx context.Context) ([]okxAssetBal, error)
	earnBal    func(ctx context.Context) ([]okxEarnBal, error)
	dcdAll     func(ctx context.Context) ([]okxexec.DcdOrder, error)
	// B2 Earn epoch recon 读件对（official 面专用——intraday shadow
	// 不触）：lendingHist=借出结算史行；assetBills=/asset/bills
	// 分页本金流扫描源（返回 perfnav.AssetBillRow——balChg 须保
	// 十进制原串，Raw 重解析防 float64 精度损）。
	lendingHist func(ctx context.Context, ccy string, afterMs, beforeMs int64, limit int) ([]okxexec.LendingRow, error)
	assetBills  func(ctx context.Context, afterBillID string) ([]perfnav.AssetBillRow, error)
}

// okxAssetBal /asset/balances 行（funding 户——bal=总余额原值）。
type okxAssetBal struct {
	Ccy, Bal string
}

// okxEarnBal /finance/savings/balance 行（amt=本金面已含 pendingAmt
// ——canon⑦锚，earnings lifetime 不入腿）。
type okxEarnBal struct {
	Ccy, Amt string
}

// perfnavReadsFor 生产装配——okcli 缺席（凭据缺）=nil 束=拍件整让位
// （面缺席非读败——与 binanceLive nil 律同形）。
func perfnavReadsFor(okcli *okxexec.Client) *perfnavReads {
	if okcli == nil {
		return nil
	}
	return &perfnavReads{
		tradingBal: func(ctx context.Context) ([]okxexec.BalanceDetail, error) {
			return okcli.AccountBalanceDetails(ctx)
		},
		fundingBal: func(ctx context.Context) ([]okxAssetBal, error) {
			rows, err := okcli.AssetBalances(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]okxAssetBal, 0, len(rows))
			for _, r := range rows {
				out = append(out, okxAssetBal{Ccy: r.Ccy, Bal: r.Bal})
			}
			return out, nil
		},
		earnBal: func(ctx context.Context) ([]okxEarnBal, error) {
			raw, err := okcli.SavingsBalance(ctx)
			if err != nil {
				return nil, err
			}
			var rows []struct {
				Ccy string `json:"ccy"`
				Amt string `json:"amt"`
			}
			if err := json.Unmarshal(raw, &rows); err != nil {
				return nil, fmt.Errorf("savings balance parse: %w", err)
			}
			out := make([]okxEarnBal, 0, len(rows))
			for _, r := range rows {
				out = append(out, okxEarnBal{Ccy: r.Ccy, Amt: r.Amt})
			}
			return out, nil
		},
		dcdAll: func(ctx context.Context) ([]okxexec.DcdOrder, error) {
			return okcli.DcdOrders(ctx) // 60s TTL 单飞缓存在 okxexec 内
		},
		lendingHist: func(ctx context.Context, ccy string, afterMs, beforeMs int64, limit int) ([]okxexec.LendingRow, error) {
			return okcli.LendingHistory(ctx, ccy, afterMs, beforeMs, limit)
		},
		assetBills: func(ctx context.Context, afterBillID string) ([]perfnav.AssetBillRow, error) {
			rows, err := okcli.AssetBills(ctx, afterBillID)
			if err != nil {
				return nil, err
			}
			out := make([]perfnav.AssetBillRow, 0, len(rows))
			for _, r := range rows {
				// balChg 原串重解析——AssetBill.BalChg float64 已
				// 精度损，Raw json 行内字段才是 venue 原值。
				var raw struct {
					BalChg json.RawMessage `json:"balChg"`
				}
				_ = json.Unmarshal(r.Raw, &raw)
				out = append(out, perfnav.AssetBillRow{
					BillID: r.BillID, Ccy: r.Ccy, TsMs: r.TsMs,
					Type: r.Type, BalChg: strings.Trim(string(raw.BalChg), `"`),
				})
			}
			return out, nil
		},
	}
}
