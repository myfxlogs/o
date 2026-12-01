// binance_dci_exec.go —— O-50205 修法④ 自动申购执行件（业主令：申购=O
// 自动完成业主不动手）：消费 research 臂落账的 fin_opp_eval proposed
// 卡（venue='binance' template=dcd_call/dcd_put）→DCI accounts 开户闸
// →avail 闸（spot+earn−payable 业主 1/3 份额）→purchaseEndTime 近闸弃轮
// →risk 闸→必要时 earn→spot 赎回腿（acct_transfer 簿记 venue=binance
// 同形 OKX earn↔trading）→balanceUpdate/REST 确认资金到位→subscribe
// （钉死表 id+orderId+depositAmount 三件，autoCompoundPlan 禁带）→
// 成交凭据行 fin_risk_decision op='binance_dci_exec'（执行件幂等锚+
// positions 接管由既有 BinanceScanner 簿记——本件只管钱径执行不重复簿记）。
// 歧态势禁补单律：subscribe 无幂等键——timeout/5xx/conn-break 后先查
// positions 定夺（有行=已成交只补凭据无行方可重试）；赎回成功+申购失败
// =现货留存下拍重试，无半腿无账。
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/risk"
	"o/internal/trading/binanceexec"
)

// dciExecIntervalS 执行拍距（var=桩测覆写锚同 binanceScanEvery 律）。
var dciExecIntervalS = 60

// dciExecCardWindowH 评估卡鲜度窗（purchase 期数小时级——窗外卡不追执）。
const dciExecCardWindowH = 6

// binanceDCIExecRun 执行件主循环（o-core SG 宿主——凭据/IP 白名单同流宿主）。
func binanceDCIExecRun(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	gate *risk.Gate, cli *binanceexec.Client) {
	beat := func(ctx context.Context) {
		if err := binanceDCIExecBeat(ctx, pool, cfg, gate, cli); err != nil {
			log.Printf("[binance-dci-exec] 拍败（下拍重试）: %v", err)
		}
	}
	beat(ctx)
	t := time.NewTicker(time.Duration(dciExecIntervalS) * time.Second) // sched-exempt-ok：执行件消费评估卡——60s 拍距对 purchaseEndTime 小时级窗口足够
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			beat(ctx)
		}
	}
}

// binanceDCIExecBeat 单拍：取鲜 proposed 卡逐张执（限 3 张/拍防长链
// 堵拍——purchase 窗口小时级余量充足）。O-52778：取卡名单=业主钦定
// 授权面（config.BinanceDCIExecTemplates——名单外模板 SQL 层即不取，
// 单卡执行前再验一次纵深双闸）。
func binanceDCIExecBeat(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	gate *risk.Gate, cli *binanceexec.Client) error {
	rows, err := pool.Query(ctx, `SELECT id,inst_id,template,net_apr FROM fin_opp_eval
		WHERE verdict='proposed' AND evidence->>'venue'='binance'
		AND template = ANY($1)
		AND ts > now() - interval '6 hours'
		ORDER BY ts DESC LIMIT 3`, cfg.BinanceDCIExecTemplates())
	if err != nil {
		return err
	}
	type card struct {
		id       int64
		instID   string
		template string
	}
	var cards []card
	for rows.Next() {
		var c card
		var apr *float64
		if err := rows.Scan(&c.id, &c.instID, &c.template, &apr); err != nil {
			rows.Close()
			return err
		}
		cards = append(cards, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range cards {
		if err := binanceDCIExecCard(ctx, pool, cfg, gate, cli, c.id, c.instID, c.template); err != nil {
			log.Printf("[binance-dci-exec] 卡 #%d %s 执败（下拍重试）: %v", c.id, c.instID, err)
		}
	}
	return nil
}

// binanceDCIExecCard 单卡执行链（顺序闸：幂等→产品新鲜→accounts→在持
// →avail→purchaseEnd→risk→redeem→subscribe；任一闸拒=跳过不炸拍）。
func binanceDCIExecCard(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	gate *risk.Gate, cli *binanceexec.Client, evalID int64, instID, template string) error {
	// O-52778 纵深闸：名单外模板零 venue 调用（取卡 SQL 同名单——
	// 双闸防名单漂移；授权范围=业主钦定裁 #51029 缺省 CALL-only）。
	if !config.BinanceDCIExecTemplateOn(cfg.BinanceDCIExecTemplates(), template) {
		return nil
	}
	prodID := strings.TrimPrefix(instID, "bnd-dci-")
	if prodID == instID || prodID == "" {
		return fmt.Errorf("inst_id 形不符: %s", instID)
	}
	ordKey := "bnd-dci-" + prodID
	var done bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fin_risk_decision
		WHERE intent->>'op'='binance_dci_exec' AND intent->>'ordId'=$1)`, ordKey).Scan(&done); err != nil {
		return err
	}
	if done {
		return nil // 已执——幂等跳
	}
	optType := "CALL"
	if template == "dcd_put" {
		optType = "PUT"
	}
	prod, err := binanceFindProduct(ctx, cfg, cli, prodID, optType)
	if err != nil {
		return err
	}
	if !prod.CanPurchase {
		return fmt.Errorf("产品不可申购（canPurchase=false）")
	}
	marginMin := 30.0
	if v, err := cfg.GetFloat("research.binance_dci.purchase_end_margin_min"); err == nil && v > 0 {
		marginMin = v
	}
	if end := prod.PurchaseEndTime.Num(); end > 0 &&
		binanceexec.NowMs() > int64(end)-int64(marginMin*60000) {
		return fmt.Errorf("近 purchaseEndTime（余 %dmin<%dmin）弃本轮", (int64(end)-binanceexec.NowMs())/60000, int64(marginMin))
	}
	if err := binanceDCIAccountsGate(ctx, pool, cli); err != nil {
		return err
	}
	positions, err := cli.DCIPositions(ctx)
	if err != nil {
		return fmt.Errorf("positions 读败: %w", err)
	}
	for _, p := range positions {
		if dciPositionMatch(p, prod) {
			return binanceDCIMarkExec(ctx, pool, evalID, ordKey, prod,
				fmt.Sprintf("venue_in_flight: positions 已有在持行（status=%s）——不重复申购", p.PurchaseStatus))
		}
	}
	avail, spotFree, earnRows, err := binanceDCIAvail(ctx, pool, cli, prod.InvestCoin)
	if err != nil {
		return err
	}
	pct := 0.5
	if v, err := cfg.GetFloat("research.binance_dci.exec_notional_pct"); err == nil && v > 0 && v <= 1 {
		pct = v
	}
	amount := math.Min(avail*pct, prod.MaxAmount.Num())
	if prod.MinAmount.Num() > 0 && amount < prod.MinAmount.Num() {
		return fmt.Errorf("申购额 %.8f<minAmount %.8f（avail=%.8f）弃轮", amount, prod.MinAmount.Num(), avail)
	}
	if amount <= 0 {
		return fmt.Errorf("avail=%v 申购额非正弃轮", avail)
	}
	// 风控律：过 risk 闸（notional=申购额×strike 价代理——CALL 锁基币
	// 按行权价折 USDT；PUT 锁计价币即 USDT 本位）。
	notional := amount * prod.StrikePrice.Num()
	if prod.InvestCoin == "USDT" || prod.InvestCoin == "USDC" {
		notional = amount
	}
	d := gate.Check(ctx, risk.Intent{
		StrategyRef: evalID, Venue: "binance", InstID: instID,
		Legs: []string{template}, NotionalUSD: notional, Leverage: 1, Kind: "open",
	})
	if !d.Allow {
		return fmt.Errorf("risk 闸拒: %s", d.Reason)
	}
	// 赎回腿：现货不够→earn 定量赎回（redeem=min(缺口,可赎回)；到账
	// 确认=REST Account() 轮询窗——balanceUpdate 事件面由流宿主落缓存，
	// 执行件直接 REST 确认（残量合规：申购链低频）。
	need := amount - spotFree
	if need > 1e-12 {
		redeemable := binanceexec.EarnRedeemable(earnRows, prod.InvestCoin)
		if redeemable <= 1e-12 {
			return fmt.Errorf("现货缺口 %.8f 而 earn 可赎回=0 弃轮", need)
		}
		if err := binanceDCIRedeem(ctx, pool, cli, prod.InvestCoin, math.Min(need, redeemable), evalID, instID); err != nil {
			return fmt.Errorf("赎回腿败: %w", err)
		}
		if err := binanceWaitSpot(ctx, cli, prod.InvestCoin, amount, 120); err != nil {
			return fmt.Errorf("赎回到账确认超时（现货仍不足——下拍重试）: %w", err)
		}
	}
	amtStr := binanceexec.FormatAmount(amount, prod.PurchaseDecimal)
	resp, err := cli.DCISubscribe(ctx, prodID, int64(prod.OrderID.Num()), amtStr)
	if err != nil {
		// 歧态势禁补单律：先查 positions 定夺——有行=已成交补凭据；
		// 无行=未成交可重试（不写凭据行）。
		positions, perr := cli.DCIPositions(ctx)
		if perr == nil {
			for _, p := range positions {
				if dciPositionMatch(p, prod) {
					return binanceDCIMarkExec(ctx, pool, evalID, ordKey, prod,
						fmt.Sprintf("ambiguous_filled: subscribe 歧态（%v）——positions 查得在持行 status=%s 补凭据", err, p.PurchaseStatus))
				}
			}
		}
		return fmt.Errorf("subscribe 歧态无在持行（可重试）: %w", err)
	}
	switch resp.PurchaseStatus {
	case "PURCHASE_SUCCESS", "PENDING":
		return binanceDCIMarkExec(ctx, pool, evalID, ordKey, prod,
			fmt.Sprintf("subscribed: subscribe 成功 status=%s amount=%s", resp.PurchaseStatus, amtStr))
	default:
		return fmt.Errorf("subscribe 回执 status=%s（非成功态——下拍重查 positions）", resp.PurchaseStatus)
	}
}
