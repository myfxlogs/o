// mover.go —— Earn 钱动执行面（回存/赎回）+留痕。律：传输败≠业务拒——transfer
// 按 clTId 查 transfer-state 定真态（同 okx-exec clOrdId 定态三分支，禁盲重发）；
// 补偿只对「确认未动」态做（在途/未知禁补偿——双动险）；钱动成=decision+cashflow
// 双行留痕（source_ref=decision id，禁推断记账）。
package earn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger"
	"o/internal/trading/okxexec"
)

// transferOutcome 划转定态三值（okx-exec 定态律的 transfer 版）。
type transferOutcome int

const (
	txMoved     transferOutcome = iota // 确认已动（含传输名败实成——state=success 定真）
	txFailed                           // 确认未动（state=failed——钱在本端原位）
	txAmbiguous                        // 在途/态不可知——禁补偿禁重发
)

const (
	transferTxSuccess = "success"
	transferTxFailed  = "failed"
)

// RedeemToTrading 开仓前置赎回：Earn 灵活赎回 usdAmt*(1+buffer bps) 回拢交易户。
// OKX 赎回为异步到账（先落 funding，可分批/滞后）——O-81783 根修：
// 赎回受理后按 savings balance 降额+funding 可动增量双证据追实际可动额，
// 分批到账分批划转；禁按发起额盲转。划转败/到账超时=fail-closed 上抛；
// 已分批动成的部分仍写 transfer 留痕（partial=true+moved_amt），账证不吞。
func (w *Worker) RedeemToTrading(ctx context.Context, usdAmt float64) error {
	if w.api == nil {
		w.rej.Inc("venue_absent")
		return fmt.Errorf("earn venue 未挂接（凭据缺席）——fail-closed 不开仓")
	}
	bps, err := w.getF("earn.redeem_buffer_bps")
	if err != nil {
		w.rej.Inc("missing_param")
		return fmt.Errorf("earn.redeem_buffer_bps: %w", err)
	}
	amt := usdAmt * (1 + bps/1e4)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.redeemInFlight(ctx) {
		w.rej.Inc("redeem_inflight")
		return fmt.Errorf("earn redeem 在途 intent 未闭环——禁重发防双动")
	}
	startSav, err := w.savingsBalanceAmt(ctx)
	if err != nil {
		return fmt.Errorf("earn redeem 前 savings 基线读败: %w", err)
	}
	startFund, err := w.api.FundingAvail(ctx, w.ccy)
	if err != nil {
		return fmt.Errorf("earn redeem 前 funding 基线读败: %w", err)
	}
	if err := w.api.SavingsRedeem(ctx, w.ccy, amt); err != nil {
		return fmt.Errorf("earn redeem %.4f: %w", amt, err) // 钱未动——fail-closed
	}
	moved, transfers, arrived, ambiguous, terr := w.moveRedeemedBatches(ctx, amt, startSav, startFund)
	meta := map[string]any{"requested_amt": amt, "moved_amt": moved,
		"partial": moved+1e-8 < amt, "arrived_amt": arrived, "transfers": transfers}
	if moved+1e-8 >= amt {
		w.afterMoveMeta(ctx, "earn_redeem", w.ccy, amt, "earn_in", amt,
			"earn", "trading",
			fmt.Sprintf("开仓前赎回 %.4f USDT 回拢交易户（notional %.4f+buffer %.1f bps，分批 %d 笔）", amt, usdAmt, bps, len(transfers)), meta)
		return nil
	}
	if moved > 0 {
		w.afterMoveMeta(ctx, "earn_redeem", w.ccy, amt, "earn_in", moved,
			"earn", "trading",
			fmt.Sprintf("开仓前赎回 %.4f USDT 仅 %.4f 已回拢交易户（partial——余量按 venue 凭据追）", amt, moved), meta)
	}
	if terr == nil {
		terr = fmt.Errorf("赎回 %.4f 到账/划转超时：arrived=%.4f moved=%.4f", amt, arrived, moved)
	}
	if moved == 0 && !ambiguous {
		// 未动成且已到账部分可补偿回停；未到账余量禁补偿（赎回仍在 venue 在途）。
		// ambiguous=划转态不可知——钱可能已在途，补偿=双动险禁补（T-0059 分型律同判）。
		comp := math.Min(amt, arrived)
		if comp > 1e-8 {
			if perr := w.api.SavingsPurchase(ctx, w.ccy, comp); perr != nil {
				w.rej.Inc("compensation_failed")
				log.Printf("ALERT [earn] 赎回未划转且回停补偿败——%.4f USDT 滞 funding 户: %v", comp, perr)
			}
		}
	}
	return fmt.Errorf("earn redeem 异步到账未闭环: %w", terr)
}

// depositIdle 闲余回存停泊：摆渡 funding 户→申购 Earn。败=计数+ALERT+同因 5min 退避（T-0059）。
// 调用方持单飞锁。
func (w *Worker) depositIdle(ctx context.Context, amt float64) (moved bool) {
	out, err := w.transfer(ctx, w.ccy, amt, okxexec.AcctTrading, okxexec.AcctFunding)
	if out != txMoved {
		w.rej.Inc("deposit_failed")
		log.Printf("ALERT [earn] 回存摆渡败 %.8f USDT（%v）——钱留交易户，同因 5min 退避", amt, err)
		return false
	}
	if err := w.api.SavingsPurchase(ctx, w.ccy, amt); err != nil {
		w.rej.Inc("deposit_failed")
		log.Printf("ALERT [earn] Earn 申购败 %.8f USDT（%v）——补偿摆回交易户", amt, err)
		if cout, cerr := w.transfer(ctx, w.ccy, amt, okxexec.AcctFunding, okxexec.AcctTrading); cout != txMoved {
			w.rej.Inc("compensation_failed")
			log.Printf("ALERT [earn] 回存补偿摆回亦败——%.8f USDT 滞 funding 户（人工升级）: %v", amt, cerr)
		}
		return false
	}
	w.afterMove(ctx, "earn_deposit", w.ccy, amt, "earn_out", -amt,
		"trading", "earn",
		fmt.Sprintf("闲资 %.8f USDT 回存 Earn 停泊（sweep_min_usd 阈上）", amt))
	return true
}

// transfer 划转+定态（T-0059 分型律）：
//   - venue 业务终拒（*APIError——58xxx/5xxxx 族）=确定单未建→txFailed 直返，
//     **禁送仲裁禁重试**（58350 终拒→误送仲裁→58129「态未定」ALERT→5s 重试死锁实证）。
//   - 传输名败（超时/5xx/conn 断）才进 transfer-state 仲裁；仲裁查询自身业务拒
//     （*APIError）=该 clientId 无单在案→txFailed（58129/51000 双坑即此态 venue 表达）；
//     查询亦传输败=txAmbiguous 禁重发禁补偿。
func (w *Worker) transfer(ctx context.Context, ccy string, amt float64, from, to string) (transferOutcome, error) {
	clTID, transID, err := w.api.AssetTransfer(ctx, ccy, amt, from, to)
	if err == nil {
		if transID != "" {
			log.Printf("[earn] transfer 成 clTId=%s transId=%s amt=%.8f", clTID, transID, amt)
		}
		holdTransit(ctx, w.pool, ccy, amt, "earn_"+from+"_"+to)
		return txMoved, nil
	}
	var ae *okxexec.APIError
	if errors.As(err, &ae) {
		w.rej.Inc("transfer_rejected")
		return txFailed, fmt.Errorf("transfer 终拒（clTId=%s code=%s）: %w", clTID, ae.Code, err)
	}
	state, serr := w.api.AssetTransferState(ctx, ccy, clTID)
	switch {
	case serr == nil && state == transferTxSuccess:
		holdTransit(ctx, w.pool, ccy, amt, "earn_"+from+"_"+to+"_arb")
		return txMoved, nil // 传输名败实成——定真态放行
	case serr == nil && state == transferTxFailed:
		return txFailed, fmt.Errorf("transfer state=failed（clTId=%s）: %w", clTID, err)
	case serr != nil && errors.As(serr, &ae):
		return txFailed, fmt.Errorf("transfer 终拒+查态无单在案（clTId=%s qcode=%s）: %w", clTID, ae.Code, err)
	default:
		w.rej.Inc("transfer_ambiguous")
		return txAmbiguous, fmt.Errorf("transfer 态未定（clTId=%s state=%s qerr=%v）: %w", clTID, state, serr, err)
	}
}

// afterMove 钱动成：decision(transfer)+cashflow 双行留痕+停泊快照事件锚定刷。
// ccy 显式传参（T-0095 v3 残币归口扩非本位币——intent 凭据行记真币种）。
// src/dst=在途 intent 源/目的子户名（O-53707 R4 逐笔闭环原料——fin_
// account.sub_type 词表；两跳链记净端点 trading→earn，funding 中间
// 户瞬态孤差走守恒闸拒/ledger_diff 显形径不吞）；空串=无在途语义
// （residual_park 等零换手归口——登记面 fail-closed 不收）。
// 留痕写败不回滚钱动（ALERT+计数；对账环差即报兜底）。
func (w *Worker) afterMove(ctx context.Context, op, ccy string, amt float64, kind string, cashAmount float64, src, dst, msg string) {
	w.afterMoveMeta(ctx, op, ccy, amt, kind, cashAmount, src, dst, msg, nil)
}

// afterMoveMeta 同 afterMove，附加 venue 执行证据进 intent JSON（partial/moved/transfers——
// O-81783 赎回异步闭环凭据；nil=原语义零差异）。
func (w *Worker) afterMoveMeta(ctx context.Context, op, ccy string, amt float64, kind string, cashAmount float64, src, dst, msg string, meta map[string]any) {
	w.dgMove() // O-69400 件②：钱动=digest action 证据（全径共用此漏斗）
	j := map[string]any{
		"kind": "transfer", "op": op, "venue": w.venue, "ccy": ccy, "amt": amt,
		"src": src, "dst": dst}
	for k, v := range meta {
		j[k] = v
	}
	intent, _ := json.Marshal(j)
	var dID int64
	if err := w.pool.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen)
		VALUES($1,'allow','transfer',$2) RETURNING id`, intent, w.cfg.Generation()).Scan(&dID); err != nil {
		w.rej.Inc("write_err")
		log.Printf("ALERT [earn] %s——decision 留痕写败: %v", msg, err)
	} else if kind == "earn_in" || kind == "earn_out" {
		// T-0060 根修：停泊/赎回=venue 内部划转（trading↔funding↔earn——
		// NAV 总额零影响）——fin_cashflow 单边落行=等额假差病灶，停写；
		// 留痕径=decision 行+md_account_events earn_parking 事件行。
	} else if kind != "" { // 残币归口零换手——无现金流事件（T-0095 v3 kind 空位）
		if _, err := ledger.Post(ctx, w.pool, ledger.Entry{
			Kind: kind, Venue: w.venue, Ccy: ccy, Amount: cashAmount,
			SourceRef: dID, SourceTable: "fin_risk_decision",
		}); err != nil {
			w.rej.Inc("write_err")
			log.Printf("ALERT [earn] %s——cashflow 留痕写败（decision #%d 已在）: %v", msg, dID, err)
		}
	}
	if ccy == w.ccy { // 快照=本位停泊面（残币归口不动 USDT 快照——免假刷）
		if err := w.refreshParkingSnapshot(ctx, parkingSrcMove); err != nil {
			log.Printf("[earn] %s——停泊快照刷败: %v", msg, err)
		}
	}
	log.Printf("[earn] %s", msg)
}

// refreshParkingSnapshot 停泊余额快照（事件锚定：boot 首读/移动后刷——周期态摄入禁新增）。
// 余额=Σamt（T-0046 ⑦根修，canon earn-amt-pending-doublecount：savings 的 amt
// 已含在途 pendingAmt——loanAmt+pendingAmt=amt 实证，再求和=双计虚高），按 ccy 过滤。
func (w *Worker) refreshParkingSnapshot(ctx context.Context, src string) error {
	if w.api == nil {
		w.rej.Inc("venue_absent")
		return fmt.Errorf("earn venue 未挂接")
	}
	raw, err := w.api.SavingsBalance(ctx)
	if err != nil {
		w.rej.Inc("snapshot_refresh_failed")
		return err
	}
	var rows []struct {
		Ccy string `json:"ccy"`
		Amt string `json:"amt"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		w.rej.Inc("snapshot_refresh_failed")
		return err
	}
	var bal float64
	for _, r := range rows {
		if r.Ccy != w.ccy {
			continue
		}
		bal += parseAmt(r.Amt)
	}
	blob, _ := json.Marshal(map[string]any{"earn_bal": bal, "src": src})
	if _, err := w.pool.Exec(ctx, `INSERT INTO md_account_events(ts,venue,channel,ccy,data)
		VALUES(now(),$1,'earn_parking',$2,$3)
		ON CONFLICT (venue,channel,ccy,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
		data=EXCLUDED.data,recv_ts=now()`, w.venue, w.ccy, blob); err != nil {
		w.rej.Inc("write_err")
		return err
	}
	return nil
}

// parseAmt venue 金额串→float（空/坏=0——快照面坏值不炸读径）。
func parseAmt(s string) float64 {
	if s == "" {
		return 0
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// holdTransit O-70660 在途划转挂账（fin_transit_hold）——币量本位
// NAV 权益读面回加源：划转受理→对端落账间三分量非原子读瞬盲结构性
// 归零。TTL 自过期+写入方顺带清场（until<now()-1d 摊销 DELETE）——漏判向非误杀向（O-70650 同哲学）。
func holdTransit(ctx context.Context, pool *pgxpool.Pool, ccy string, amt float64, note string) {
	if pool == nil || amt <= 0 {
		return
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_transit_hold(ccy,amt,until,note)
		VALUES($1,$2,now()+interval '120 seconds',$3)`, ccy, amt, note); err != nil {
		log.Printf("WARN [earn] 在途挂账写败 %s %.4f: %v", ccy, amt, err)
		return
	}
	// 终态径（fin_surface_lifecycle 登记）：过期行顺带清场——低频
	// 划转摊销 DELETE，活窗行率=并发在途数≈个位。
	_, _ = pool.Exec(ctx, `DELETE FROM fin_transit_hold WHERE until < now()-interval '1 day'`)
}
