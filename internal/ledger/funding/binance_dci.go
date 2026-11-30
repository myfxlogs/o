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
package funding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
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
	for _, p := range pos {
		if err := s.bookDCI(ctx, p); err != nil {
			s.rej.Inc("dci_write_err")
			log.Printf("[ledger] binance DCI 簿记败（id=%s 跳过续扫）: %v", p.Ref, err)
		}
	}
}

// bookDCI 单仓簿记：在持态→基线凭据+dcd_out 申购腿（幂等）；SETTLED→
// 结算凭据+本金/息腿（先补基线——首见即已结算的仓同拍收敛两段）。
func (s *BinanceScanner) bookDCI(ctx context.Context, p BinanceDCIPosition) error {
	ordKey := "bnd-dci-" + p.Ref
	if p.Status == "SETTLED" || p.Status == "REFUND_SUCCESS" {
		if err := s.ensureDCIBaseline(ctx, p, ordKey); err != nil {
			return err
		}
		return s.bookDCISettle(ctx, p, ordKey)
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

// bookDCISettle 结算腿簿记：dcd_settle 凭据+本金腿 dcd_in+息腿
// trade_pnl 同事务。REFUND_SUCCESS=申购失败退款径——本金全额回无息
// （息腿缺省不臆造）。fixing 缺席=fail-closed 不簿（err 上抛下拍重试）。
func (s *BinanceScanner) bookDCISettle(ctx context.Context, p BinanceDCIPosition, ordKey string) error {
	var have bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fin_risk_decision
		WHERE intent->>'op'='dcd_settle' AND intent->>'ordId'=$1)`, ordKey).Scan(&have); err != nil {
		return err
	}
	if have {
		return nil
	}
	var proceedsCcy string
	var principal, interest float64
	var fixing float64
	var exercised bool
	settleTs := p.SettleDate
	if settleTs.IsZero() {
		settleTs = time.Now().UTC()
	}
	switch {
	case p.Status == "REFUND_SUCCESS":
		// 退款径：本金全额回申购币、无息（venue 退款语义——息臆造禁）。
		proceedsCcy, principal = p.InvestCoin, p.SubAmt
	case p.OptionType == "CALL" || p.OptionType == "PUT":
		fx, ferr := s.dciFixing(ctx, p, settleTs)
		if ferr != nil {
			return ferr // fixing 缺席 fail-closed——不簿待下拍
		}
		fixing = fx
		exercised = dciExercised(p.OptionType, p.Strike, fx)
		interest = p.SubAmt * p.APR * p.DurationDays / 365
		if !exercised {
			proceedsCcy, principal = p.InvestCoin, p.SubAmt
			break
		}
		// 行权：申购额+息按约定汇率折备兑币（CALL=卖高×strike 得
		// exercisedCoin；PUT=买低÷strike 得 exercisedCoin）。
		var rate float64
		if p.OptionType == "CALL" {
			rate = p.Strike
		} else {
			if p.Strike <= 0 {
				return fmt.Errorf("DCI strike 缺（id=%s）", p.Ref)
			}
			rate = 1 / p.Strike
		}
		proceedsCcy = p.ExercisedCoin
		principal = p.SubAmt * rate
		interest = interest * rate
	default:
		return fmt.Errorf("DCI optionType 未识（id=%s type=%s）", p.Ref, p.OptionType)
	}
	if proceedsCcy == "" || !fundCcyOK(proceedsCcy) {
		s.rej.Inc("bad_binance_ccy")
		return fmt.Errorf("DCI 回款币不入册（id=%s ccy=%s）", p.Ref, proceedsCcy)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	intent, _ := json.Marshal(map[string]any{
		"op": "dcd_settle", "kind": "transfer", "venue": "binance",
		"ccy": proceedsCcy, "amt": principal + interest, "ordId": ordKey,
		"productId": p.Ref, "optionType": p.OptionType,
		"investCoin": p.InvestCoin, "exercisedCoin": p.ExercisedCoin,
		"subAmt": p.SubAmt, "strike": p.Strike, "apr": p.APR,
		"durationDays": p.DurationDays, "fixing": fixing,
		"exercised": exercised, "settleStatus": p.Status,
		"venue_row": json.RawMessage(p.Raw)})
	var credID int64
	if err := tx.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'allow','transfer',1,'open') RETURNING id`, intent).Scan(&credID); err != nil {
		return err
	}
	occurred := settleTs
	if p.PurchaseEnd.IsZero() {
		occurred = time.Now().UTC()
	}
	if principal != 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
			(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
			VALUES('dcd_in','binance',$1,$2,'binance:main',$3,'fin_risk_decision',$4)`,
			proceedsCcy, principal, credID, occurred); err != nil {
			return err
		}
	}
	if interest != 0 {
		// spec 钦定：settle 息腿=trade_pnl（结构化产品收益=交易损益域——
		// 非 interest 收入 kind、非注资）。
		if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
			(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
			VALUES('trade_pnl','binance',$1,$2,'binance:main',$3,'fin_risk_decision',$4)`,
			proceedsCcy, interest, credID, occurred); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// dciExercised 行权判定（CALL=fixing≥strike Sell High；PUT=fixing≤strike
// Buy Low——Binance DCI 钉口径）。
func dciExercised(optionType string, strike, fixing float64) bool {
	if optionType == "CALL" {
		return fixing >= strike
	}
	return fixing <= strike
}

// dciFixing 结算参考价（fixing≈settleDate 前最近 md_ticks——持仓币对
// 现货对；稳定币侧归一 USDT/USD——{BTC,USDT} 族=BTC-USDT tick 直读；
// 无对/超 72h 陈=fail-closed err 不簿）。
func (s *BinanceScanner) dciFixing(ctx context.Context, p BinanceDCIPosition, settleTs time.Time) (float64, error) {
	cands := dciPairCandidates(p.InvestCoin, p.ExercisedCoin)
	if len(cands) == 0 {
		return 0, fmt.Errorf("DCI 币对无法定价（invest=%s exercised=%s）", p.InvestCoin, p.ExercisedCoin)
	}
	for _, inst := range cands {
		var px *float64
		var ts time.Time
		err := s.pool.QueryRow(ctx, `SELECT last,ts FROM md_ticks
			WHERE inst_id=$1 AND venue<>'sim' AND ts<=$2
			ORDER BY ts DESC LIMIT 1`, inst, settleTs).Scan(&px, &ts)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return 0, err
		}
		if px == nil || *px <= 0 {
			continue
		}
		if time.Since(ts) > 72*time.Hour {
			// fixing 锚 tick 超 72h 陈=行情史缺段——fail-closed 不簿
			// （错价簿记比不簿更毒；持仓保持下拍重试显形）。
			return 0, fmt.Errorf("DCI fixing 陈旧超窗（inst=%s ts=%s settle=%s）", inst, ts, settleTs)
		}
		return *px, nil
	}
	return 0, fmt.Errorf("DCI fixing 无 tick（settle=%s cands=%v）", settleTs, cands)
}

// dciPairCandidates 结算币对行情键候选（稳定币侧 USDT/USD 归一——
// {BTC,USDT}/{BTC,USD}→BTC-USDT；双向皆非稳币=空集 fail-closed）。
func dciPairCandidates(invest, exercised string) []string {
	stable := map[string]bool{"USDT": true, "USD": true, "USDC": true, "FDUSD": true}
	var volatile string
	switch {
	case stable[invest] && !stable[exercised]:
		volatile = exercised
	case stable[exercised] && !stable[invest]:
		volatile = invest
	default:
		return nil // 双稳币或双非稳币——strike 汇率无法单对定价
	}
	return []string{volatile + "-USDT", volatile + "-USDT-SWAP", volatile + "-USD"}
}
