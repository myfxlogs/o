// redeem_async.go —— O-81783 Earn 赎回异步到账执行面：SavingsRedeem
// 受理后钱分批落 funding（venue 实证非即时），按 savings 降额∧funding
// 可动增量双证据追实际可动额分批划转；在途 intent 闸禁重发防双动；
// partial 证据随 afterMoveMeta 落 intent JSON 供 ledger venue 凭据径归因。
package earn

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"

	"o/internal/trading/okxexec"
)

// redeemInFlight 同 venue/ccy 赎回 intent 未闭环判（禁重发防双动）。
// 表读败=fail-closed 按在途处理——钱动安全优于开仓时效。
func (w *Worker) redeemInFlight(ctx context.Context) bool {
	var n int
	err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_transit_intent
		WHERE op='earn_redeem' AND venue=$1 AND ccy=$2
		AND state IN ('open','partial')`, w.venue, w.ccy).Scan(&n)
	if err != nil {
		log.Printf("WARN [earn] 赎回在途 intent 读败——fail-closed 禁重发: %v", err)
		return true
	}
	return n > 0
}

// savingsBalanceAmt 当前 ccy 的 savings amt（amt 已含 pendingAmt，
// canon earn-amt-pending-doublecount——不得再加总）。
func (w *Worker) savingsBalanceAmt(ctx context.Context) (float64, error) {
	raw, err := w.api.SavingsBalance(ctx)
	if err != nil {
		return 0, err
	}
	var rows []struct {
		Ccy string `json:"ccy"`
		Amt string `json:"amt"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return 0, err
	}
	var bal float64
	for _, r := range rows {
		if r.Ccy == w.ccy {
			bal += parseAmt(r.Amt)
		}
	}
	return bal, nil
}

type redeemTransferEvidence struct {
	Amt     float64 `json:"amt"`
	ClTID   string  `json:"cltid,omitempty"`
	TransID string  `json:"transid,omitempty"`
}

// moveRedeemedBatches 赎回受理后追实际可动额并分批划转。savings 降额
// 证明钱已离开 Earn；funding 净增+已转出回补证明到账可动。双证据取小，
// 防把 funding 户既有/外部资金误当赎回款。返回 moved/arrived 供 partial
// 留痕；终拒/歧义/超时均以 error 上抛，调用面 fail-closed。
func (w *Worker) moveRedeemedBatches(ctx context.Context, amt, startSav, startFund float64) (float64, []redeemTransferEvidence, float64, bool, error) {
	wait := w.redeemSettleWait
	if wait <= 0 {
		wait = 90 * time.Second
	}
	poll := w.redeemSettlePoll
	if poll <= 0 {
		poll = 500 * time.Millisecond
	}
	deadline := time.Now().Add(wait)
	var moved, arrived float64
	var outEv []redeemTransferEvidence
	for {
		sav, serr := w.savingsBalanceAmt(ctx)
		fund, ferr := w.api.FundingAvail(ctx, w.ccy)
		if serr == nil && ferr == nil {
			savDrop := math.Max(0, startSav-sav)
			fundGain := math.Max(0, fund-startFund+moved)
			arrived = math.Min(amt, math.Min(savDrop, fundGain))
			movable := math.Min(arrived-moved, amt-moved)
			if movable > 1e-6 {
				out, terr := w.transfer(ctx, w.ccy, movable, okxexec.AcctFunding, okxexec.AcctTrading)
				if out == txMoved {
					moved += movable
					outEv = append(outEv, redeemTransferEvidence{Amt: movable})
					if moved+1e-8 >= amt {
						return moved, outEv, arrived, false, nil
					}
					continue
				}
				return moved, outEv, arrived, out == txAmbiguous, terr
			}
		}
		if time.Now().After(deadline) {
			return moved, outEv, arrived, false, fmt.Errorf("到账等待逾 %s", wait)
		}
		select {
		case <-ctx.Done():
			return moved, outEv, arrived, false, ctx.Err()
		case <-time.After(poll): // sched-exempt-ok：赎回到账确认退避轮询（一次性有界等待非周期调度——异步到账终态追踪 90s 窗）
		}
	}
}
