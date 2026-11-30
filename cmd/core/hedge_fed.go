package main

// hedge_fed.go —— O-41030 hedge 执行腿件（棘轮拆件——调仓执行+
// 保证金前置摆渡面）。律同 hedge.go 头注。

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/legset"
	"o/internal/trading/okxexec"
)

// hedgeAdjust 调一腿：diff>0=加空卖/diff<0=减空买回 ReduceOnly 必置
// （防反向新开）。防御闸=卖侧 cur+本单≤inv×ratio+ε 复核（目标导出已
// 保证，闸防未来改动穿透）。clOrdId=hdge-<ns> 每次尝试唯一；传输败→
// ResolveOrderDetail 同 clOrdId 三分支，live/part=下拍按目标差自愈
// 不补单。返回=true=本拍已有调仓腿在途/已成（缺口告警让位一拍）。
func hedgeAdjust(ctx context.Context, pool *pgxpool.Pool, venue hedgeVenue,
	instID string, meta hedgeMeta, diff, inv, ratio, shortBTC float64, dual bool,
	redeem func(context.Context, float64) error) bool {
	side := "sell"
	qtyBTC := diff
	ro := false
	posSide := ""
	if diff < 0 {
		side, qtyBTC, ro = "buy", -diff, true
	}
	if dual {
		posSide = "short" // 坑处置:双向户开仓腿 posSide 必带——空省=51000
		// posSide error（生产实勘;net 户 omitempty 空省——T-0040 钉死表）
	}
	contracts := float64(int64(qtyBTC/meta.ctVal/meta.lotSz)) * meta.lotSz
	if contracts < meta.minSz {
		log.Printf("[hedge] 调仓量 %.6fBTC→%.4f张<minSz %.4f——跳腿（阈内抖守）", qtyBTC, contracts, meta.minSz)
		return false
	}
	if side == "sell" && shortBTC+contracts*meta.ctVal > inv*ratio+1e-9 {
		_, _ = pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('探测席','量表','hedge_gate',$1)`,
			fmt.Sprintf("hedge 防御闸拒动：cur %.6f+本单 %.6f > 库存 %.6f×ratio %.3f=%.6f——投机空头永禁", shortBTC, contracts*meta.ctVal, inv, ratio, inv*ratio))
		return false
	}
	if side == "sell" {
		// 坑处置:开仓腿保证金前置按需摆渡（51008 insufficient margin 生产
		// 实勘——钱全泊 Earn 而下单径不带补给=永久拒单;margin_open JIT
		// 赎回同件,earn_redeem 意向行落账后 sweep 15min 豁免罩窗,
		// 摆渡款不被扫回 Earn——「earn 比下单快」病灶同源已免疫）。
		if err := hedgeMarginFed(ctx, pool, venue, instID, contracts*meta.ctVal, dual, redeem); err != nil {
			log.Printf("[hedge] sell 保证金前置补给败——本腿让位: %v", err)
			hedgeExecRow(ctx, pool, instID, side, contracts*meta.ctVal, "", fmt.Sprintf("margin_fed_skip err=%v", err))
			return false
		}
	}
	clOrdID := fmt.Sprintf("hdge%d", time.Now().UnixNano()) // 坑处置:OKX clOrdId 只收英数≤32——连字符=51000(KB okx-clordid-charset-alnum-only 在册再造,hdge<ns> 对 mgo/mgc 族形)
	if _, err := venue.PlaceOrder(ctx, okxexec.OrderParams{
		InstID: instID, TdMode: "cross", Side: side, OrdType: "market",
		Sz: strconv.FormatFloat(contracts, 'f', -1, 64), ClOrdID: clOrdID,
		PosSide: posSide, ReduceOnly: ro}); err != nil {
		st, _, _, _, _, rerr := venue.ResolveOrderDetail(ctx, instID, clOrdID)
		if rerr == nil && (st == okxexec.StateFilled || st == okxexec.StateLive) {
			hedgeExecRow(ctx, pool, instID, side, contracts*meta.ctVal, clOrdID, fmt.Sprintf("transport_err_but_%s", st))
			return true
		}
		log.Printf("[hedge] %s 下单败 clOrdId=%s err=%v 定态=%v/%v——下拍按目标差自愈", side, clOrdID, err, st, rerr)
		hedgeExecRow(ctx, pool, instID, side, contracts*meta.ctVal, clOrdID, fmt.Sprintf("order_rej err=%v state=%s", err, st))
		return false
	}
	st, avgPx, fillSz, fee, feeCcy, rerr := venue.ResolveOrderDetail(ctx, instID, clOrdID)
	state := string(st)
	if rerr != nil {
		state = "resolve_err"
	} else if st == okxexec.StateFilled {
		state = fmt.Sprintf("filled_avg%.2f_fill%.4f", avgPx, fillSz)
	}
	hedgeExecRow(ctx, pool, instID, side, fillSz*meta.ctVal, clOrdID,
		fmt.Sprintf("%s fee=%.4f%s", state, fee, feeCcy))
	return st != okxexec.StateAbsent
}

// hedgeMarginFed 开仓腿保证金预算：名义(qtyBTC×mark 价)/杠杆=IM 需求，
// trading 可用不足→earn.RedeemToTrading 按需摆渡缺口（margin_open JIT
// 同件——赎回落 earn_redeem 意向行,sweep 15min 豁免罩窗款不被扫回）。
// 任一读面败/缝缺席=fail-closed 上抛（杠杆缺读不猜——预算错=越仓）。
func hedgeMarginFed(ctx context.Context, pool *pgxpool.Pool, venue hedgeVenue,
	instID string, qtyBTC float64, dual bool, redeem func(context.Context, float64) error) error {
	px, _, _, ok := legset.MarkPx(ctx, pool, "okx", instID)
	if !ok {
		return fmt.Errorf("mark 价缺读")
	}
	posSide := "net"
	if dual {
		posSide = "short"
	}
	lever, err := venue.Leverage(ctx, instID, "cross", posSide)
	if err != nil {
		return fmt.Errorf("杠杆读败: %w", err)
	}
	avail, err := venue.TradingAvailBal(ctx, "USDT")
	if err != nil {
		return fmt.Errorf("交易户可用读败: %w", err)
	}
	if need := qtyBTC * px / lever; avail < need {
		if redeem == nil {
			return fmt.Errorf("保证金缺口 %.2f>可用 %.2f 且赎回缝缺席", need, avail)
		}
		if err := redeem(ctx, need-avail); err != nil {
			return fmt.Errorf("按需赎回 %.2f 败: %w", need-avail, err)
		}
		log.Printf("[hedge] 保证金按需摆渡 %.2f USDT Earn→trading（名义 %.2f/杠杆 %.0fx 需 %.2f 原可用 %.2f）",
			need-avail, qtyBTC*px, lever, need, avail)
	}
	return nil
}
