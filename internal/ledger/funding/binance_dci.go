// binance_dci.go —— Binance 双币赢（DCI）结算承接簿记（O-49274：
// 业主手动押注按本金+息结算单簿记——申购腿 dcd_out/dcd_in transfer
// counted 配对互抵，息腿=trade_pnl（spec 钦定——非 interest 收入 kind、
// 非注资 owner_in/deposit：结构化产品收益=交易损益域）。
// 幂等=凭据在册即整组跳（op='dcd_baseline'/'dcd_settle'×ordId 唯一——
// fin_0233 索引硬约束，ordId 加 bnd-dci- 前缀防与 OKX 数字 ordId 撞键）。
// 结算推导：positions 端点无结算额字段——息=sub×apr×dur/365；行权判
// 定=fixing（settleDate 前最近 md_ticks 价）vs strike（CALL≥/PUT≤）；
// 行权后本金+息按约定汇率折 exercisedCoin（CALL×strike/PUT÷strike）。
// fixing 取不到=fail-closed 不簿（仓位保持下拍重试，零猜账）。
// 账本纪元律（O-52774 幽灵敞口根修——实现=binance_dci_epoch.go）：
// epoch=venue 入册时点；settleDate<epoch 史单无基线跳过/有基线作废；
// 纪元内结算滞留>24h 升件显形（静默重试环出口）。
package funding

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"
)

// BinanceDCIPosition 币安双币赢持仓行（binanceexec 方言转件——账本域
// 不反向依赖交易域，cmd 装配层转换同 BinanceDepositRow 律）。
type BinanceDCIPosition struct {
	Ref           string // 幂等键——venue position id（ordId 加前缀组凭据键）
	InvestCoin    string // 申购币（deposit currency）
	ExercisedCoin string // 备兑币（alternate currency）
	SubAmt        float64
	Strike        float64
	DurationDays  float64
	SettleDate    time.Time // ms epoch→UTC
	Status        string    // purchaseStatus 七态
	APR           float64   // 年化小数
	PurchaseEnd   time.Time // ms epoch→UTC
	OptionType    string    // CALL=Sell High / PUT=Buy Low
	Raw           json.RawMessage
}

// BinanceDCISrc DCI 持仓只读源（binanceexec 适配——nil=读件缺席让位）。
type BinanceDCISrc interface {
	DCIPositions(ctx context.Context) ([]BinanceDCIPosition, error)
}

// dciInFlight 资金锁仓态（申购腿该簿——PENDING=申购中/PURCHASE_SUCCESS=
// 成交/SETTLING=结算中；PURCHASE_FAIL/REFUND_* 另径）。
func dciInFlight(st string) bool {
	switch st {
	case "PENDING", "PURCHASE_SUCCESS", "SETTLING":
		return true
	}
	return false
}

// scanDCI DCI 持仓巡检段（BinanceScanner.Scan 尾挂——读败只 log 不炸
// 入金主径；单仓写败跳过续扫）。
func (s *BinanceScanner) scanDCI(ctx context.Context, src BinanceDCISrc) {
	if src == nil {
		return
	}
	pos, err := src.DCIPositions(ctx)
	if err != nil {
		s.rej.Inc("dci_read_err")
		log.Printf("[ledger] binance DCI 持仓读败（下拍重试）: %v", err)
		return
	}
	epoch, epochOK := s.dciEpoch(ctx) // 每拍读一次——不逐仓查库
	for _, p := range pos {
		if err := s.bookDCI(ctx, p, epoch, epochOK); err != nil {
			s.rej.Inc("dci_write_err")
			log.Printf("[ledger] binance DCI 簿记败（id=%s 跳过续扫）: %v", p.Ref, err)
		}
	}
}

// bookDCI 单仓簿记：在持态→基线凭据+dcd_out 申购腿（幂等）；SETTLED→
// 结算凭据+本金/息腿（先补基线——首见即已结算的仓同拍收敛两段）。
// 纪元前史单先判（epochOK∧settleDate<epoch→作废/跳过径）；纪元内
// SETTLED 结算败且滞留>24h=升件显形（静默重试环出口）。
func (s *BinanceScanner) bookDCI(ctx context.Context, p BinanceDCIPosition, epoch time.Time, epochOK bool) error {
	ordKey := "bnd-dci-" + p.Ref
	if p.Status == "SETTLED" || p.Status == "REFUND_SUCCESS" {
		if epochOK && dciPreEpoch(p, epoch) {
			return s.bookDCIPreEpoch(ctx, p, ordKey, epoch)
		}
		if err := s.ensureDCIBaseline(ctx, p, ordKey); err != nil {
			return err
		}
		if err := s.bookDCISettle(ctx, p, ordKey); err != nil {
			// 滞留显形（d——binance_dci_epoch.go）：基线在册但结算腿
			// fail-closed 不落=幽灵敞口常驻风险闸分子——>24h 升件一次。
			s.dciSettleStuckEsc(ctx, p, ordKey, err)
			return err
		}
		return nil
	}
	if dciInFlight(p.Status) {
		return s.ensureDCIBaseline(ctx, p, ordKey)
	}
	return nil // PURCHASE_FAIL/REFUNDING——无资金锁定实待下拍
}

// ensureDCIBaseline 申购腿幂等补挂：dcd_baseline 凭据+dcd_out 负腿
// 同事务（形同 OKX dcdBaselineWrite——ordId 前缀防撞键；occurred=
// purchaseEndTime 申购锚回填时序真）。
func (s *BinanceScanner) ensureDCIBaseline(ctx context.Context, p BinanceDCIPosition, ordKey string) error {
	var have bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fin_risk_decision
		WHERE intent->>'op'='dcd_baseline' AND intent->>'ordId'=$1)`, ordKey).Scan(&have); err != nil {
		return err
	}
	if have {
		return nil
	}
	if p.SubAmt <= 0 || p.InvestCoin == "" {
		return fmt.Errorf("DCI 申购额/币缺（id=%s）", p.Ref)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	intent, _ := json.Marshal(map[string]any{
		"op": "dcd_baseline", "kind": "transfer", "venue": "binance",
		"ccy": p.InvestCoin, "amt": p.SubAmt, "ordId": ordKey,
		"productId": p.Ref, "optionType": p.OptionType,
		"strike": p.Strike, "settleDate": p.SettleDate,
		"venue_row": json.RawMessage(p.Raw)})
	var credID int64
	if err := tx.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'allow','transfer',1,'open') RETURNING id`, intent).Scan(&credID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
		VALUES('dcd_out','binance',$1,$2,'binance:main',$3,'fin_risk_decision',$4)`,
		p.InvestCoin, -p.SubAmt, credID, p.PurchaseEnd); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
