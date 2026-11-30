// binance_dci_exec_aux.go —— O-50205 执行件辅助件（binance_dci_exec.go
// 棘轮拆分——主链/辅助两件同包）：产品新鲜拉取+pairs 配置+accounts
// 开户闸+avail 读件+赎回腿簿记+资金到账确认+执行凭据行+歧态势持仓
// 对拍。语义零动——纯文件面拆分。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/funding"
	"o/internal/platform/condreq"
	"o/internal/platform/config"
	"o/internal/trading/binanceexec"
)

// binanceFindProduct 产品新鲜拉取（陈旧评估卡不盲执——执行时点目录
// 重读对拍：pairs 配置全扫该 optType 两向找 id 命中）。
func binanceFindProduct(ctx context.Context, cfg *config.Client, cli *binanceexec.Client,
	prodID, optType string) (binanceexec.DCIProduct, error) {
	pairs := binanceDCIPairsCfg(cfg)
	for _, pair := range pairs {
		seg := strings.SplitN(pair, "-", 2)
		if len(seg) != 2 {
			continue
		}
		base, quote := seg[0], seg[1]
		var ex, inv string
		if optType == "CALL" {
			ex, inv = quote, base
		} else {
			ex, inv = base, quote
		}
		rows, err := cli.DCIProductList(ctx, optType, ex, inv)
		if err != nil {
			continue // 单对败不挡余对（执行件 fail-soft——卡拒下拍重试）
		}
		for _, p := range rows {
			if string(p.ID) == prodID {
				return p, nil
			}
		}
	}
	return binanceexec.DCIProduct{}, fmt.Errorf("产品 %s 不在当前目录（已下架/参数漂移）", prodID)
}

// binanceDCIPairsCfg 执行件对清单（与 research 臂同键 research.dcd.binance_pairs）。
func binanceDCIPairsCfg(cfg *config.Client) []string {
	v, err := cfg.GetString("research.dcd.binance_pairs")
	if err != nil {
		return []string{"BTC-USDT"}
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.Trim(strings.TrimSpace(p), `"`); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"BTC-USDT"}
	}
	return out
}

// binanceDCIAccountsGate DCI accounts 开户闸（钉死表：首申购前必查——
// 未开/无购买权限=condreq 请业主 App 手动开一次，系统不代开）。
func binanceDCIAccountsGate(ctx context.Context, pool *pgxpool.Pool, cli *binanceexec.Client) error {
	rows, err := cli.DCIAccounts(ctx)
	if err != nil {
		return fmt.Errorf("dci accounts 读败: %w", err)
	}
	for _, r := range rows {
		if on, _ := r["enablePurchase"].(bool); on {
			return nil
		}
	}
	if err := condreqForDCIAccount(ctx, pool); err != nil {
		log.Printf("[binance-dci-exec] accounts condreq 落账败: %v", err)
	}
	return fmt.Errorf("DCI 账户未开/无购买权限——condreq 已落请业主 App 开通")
}

// binanceDCIAvail avail=spot(流缓存鲜值/REST 兜底)+earn 可赎回−
// PartnerPayable（业主 1/3 份额闸——与 research 臂 binanceCoins 同口径）。
func binanceDCIAvail(ctx context.Context, pool *pgxpool.Pool, cli *binanceexec.Client,
	ccy string) (avail, spotFree float64, earnRows []binanceexec.EarnPositionRow, err error) {
	spot, err := cli.Account(ctx)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("account 读败: %w", err)
	}
	spotFree = spot[ccy]
	earnRows, err = cli.EarnFlexiblePosition(ctx, ccy)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("earn position 读败: %w", err)
	}
	earn := 0.0
	for _, r := range earnRows {
		if r.CanRedeem {
			earn += r.TotalAmount.Num()
		}
	}
	pay, err := funding.PartnerPayable(ctx, pool, "binance", ccy)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("partner_payable: %w", err)
	}
	total := spotFree + earn
	avail = total - pay
	if avail < 0 {
		avail = 0
	}
	return avail, spotFree, earnRows, nil
}

// binanceDCIRedeem 赎回腿+簿记（fin_risk_decision 凭据+acct_transfer 双腿
// 同形 OKX earn↔trading：binance:earn −amt / binance:main +amt——
// venue=binance 业主 1/3 份额口径；source_table=fin_risk_decision）。
func binanceDCIRedeem(ctx context.Context, pool *pgxpool.Pool, cli *binanceexec.Client,
	ccy string, amount float64, evalID int64, instID string) error {
	var productID string
	prods, err := cli.EarnFlexibleList(ctx, ccy)
	if err != nil {
		return fmt.Errorf("earn list: %w", err)
	}
	for _, p := range prods {
		if p.CanPurchase {
			productID = p.ProductID
			break
		}
	}
	if productID == "" {
		return fmt.Errorf("earn 产品缺（ccy=%s）", ccy)
	}
	redeemID, err := cli.EarnRedeem(ctx, productID, amount, false)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	intent, _ := json.Marshal(map[string]any{
		"op": "binance_earn_redeem", "kind": "transfer", "venue": "binance",
		"ccy": ccy, "amt": amount, "redeemId": redeemID,
		"destAccount": "SPOT", "evalId": evalID, "instId": instID})
	var credID int64
	if err := tx.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'allow','transfer',1,'open') RETURNING id`, intent).Scan(&credID); err != nil {
		return err
	}
	for _, leg := range [][2]any{{"binance:earn", -amount}, {"binance:main", amount}} {
		if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
			(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
			VALUES('acct_transfer','binance',$1,$2,$3,$4,'fin_risk_decision',now())`,
			ccy, leg[1], leg[0], credID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// binanceWaitSpot 赎回到账确认（REST Account() 轮询——间隔 5s 窗 120s；
// balanceUpdate 事件面流宿主已落缓存，本件 REST 残量合规）。
func binanceWaitSpot(ctx context.Context, cli *binanceexec.Client, ccy string, need float64, waitS int) error {
	deadline := time.Now().Add(time.Duration(waitS) * time.Second)
	for time.Now().Before(deadline) {
		bal, err := cli.Account(ctx)
		if err == nil && bal[ccy] >= need-1e-12 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second): // sched-exempt-ok：waitSpot 到账确认退避轮询（一次性等待非周期调度——赎回链低频残量面）
		}
	}
	return fmt.Errorf("waitSpot 超时 ccy=%s need=%.8f", ccy, need)
}

// binanceDCIMarkExec 执行凭据行（幂等锚——intent.op='binance_dci_exec'
// ordId=产品键；venue_row 全载溯源）。
func binanceDCIMarkExec(ctx context.Context, pool *pgxpool.Pool, evalID int64,
	ordKey string, prod binanceexec.DCIProduct, note string) error {
	raw, _ := json.Marshal(prod)
	intent, _ := json.Marshal(map[string]any{
		"op": "binance_dci_exec", "kind": "transfer", "venue": "binance",
		"ordId": ordKey, "evalId": evalID, "note": note,
		"productId": string(prod.ID), "optionType": prod.OptionType,
		"investCoin": prod.InvestCoin, "exercisedCoin": prod.ExercisedCoin,
		"strike": prod.StrikePrice.Num(), "orderId": prod.OrderID.Num(),
		"venue_row": json.RawMessage(raw)})
	_, err := pool.Exec(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'allow','transfer',1,'open')`, intent)
	return err
}

// condreqForDCIAccount accounts 未开 condreq（kind=permission venue=
// binance surface=dci——pending 撞刷新不重行；榜行同事务落）。
func condreqForDCIAccount(ctx context.Context, pool *pgxpool.Pool) error {
	return condreq.Request(ctx, pool, "permission", "binance", "dci",
		`{"ask":"DCI product accounts 未开/enablePurchase=false——请业主 App 开通双币赢账户（申购权限一次手动开，系统不代开）"}`)
}

// dciPositionMatch 在持行对拍（产品六元组：invest/exercised/strike/
// settleDate/optionType 全等——subscriptionAmt 不等=不同笔不误配）。
func dciPositionMatch(p binanceexec.DCIPosition, prod binanceexec.DCIProduct) bool {
	switch p.PurchaseStatus {
	case "PENDING", "PURCHASE_SUCCESS", "SETTLING":
	default:
		return false
	}
	return p.InvestCoin == prod.InvestCoin && p.ExercisedCoin == prod.ExercisedCoin &&
		p.OptionType == prod.OptionType &&
		math.Abs(p.StrikePrice.Num()-prod.StrikePrice.Num()) < 1e-9 &&
		int64(p.SettleDate.Num()) == int64(prod.SettleDate.Num())
}
