// binance_dci_epoch.go —— Binance DCI 账本纪元律（O-52774 幽灵敞口
// 根修）：epoch=fin_venue_roster.binance.created_at（venue 入册时点=
// O 对该户观测面起点）。SETTLED/REFUND 且 settleDate<epoch=纪元前
// 史单：无基线=整单跳过零写（dci_pre_epoch_skip——史单不属本账期）；
// 有基线无结算=写「纪元前作废结算」（dcd_settle 凭据 ccy=” 防
// FundCcy 把 binance:funding/earn×ccy 注册成基金币域——作废单无真实
// 回款；+dcd_in 本金腿与既有 dcd_out 互抵，内部移动 counted 域净零；
// 息腿不写——纪元前收益不属本账期臆造禁）。epoch 读败/名册无行=
// 不猜纪元行为同现状（fail-closed 显 log 不静默）。
// 滞留显形：纪元内 bookDCISettle 败且 settleDate 距今>24h=升件一次
// （dci_settle_stuck×ordKey，escpost.Insert 唯一写径+窗内未销去重——
// fail-closed 静默重试环必须有显形出口，幽灵敞口锁死全系统开仓
// ~1 天无人知=本案实证）。
package funding

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"o/internal/platform/escpost"
)

// dciEpoch 账本纪元读面（每拍一次传入——不逐仓查库）。
func (s *BinanceScanner) dciEpoch(ctx context.Context) (time.Time, bool) {
	var ts time.Time
	if err := s.pool.QueryRow(ctx, `SELECT created_at FROM fin_venue_roster
		WHERE venue='binance'`).Scan(&ts); err != nil {
		log.Printf("[ledger] binance DCI 纪元读败（%v——纪元前分支让位行为同现状）", err)
		return time.Time{}, false
	}
	return ts, true
}

// dciPreEpoch 纪元前史单判（纯函数可单测）：settleDate<epoch=venue 入册
// 前已结算——O 对该户零观测期的事件不回灌本账期。settleDate 缺=不判
// 纪元前（fail-closed 落现状径）。
func dciPreEpoch(p BinanceDCIPosition, epoch time.Time) bool {
	return !p.SettleDate.IsZero() && p.SettleDate.Before(epoch)
}

// bookDCIPreEpoch 纪元前史单径：无基线=整单跳过零写；有基线无结算=
// 同事务写作废结算凭据（ccy=”）+dcd_in 本金腿。幂等=dcd_settle×ordId
// 唯一索引兜底（凭据只增不改铁律——不删基线，写退役凭据收敛读面）。
func (s *BinanceScanner) bookDCIPreEpoch(ctx context.Context, p BinanceDCIPosition, ordKey string, epoch time.Time) error {
	var haveSettle bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fin_risk_decision
		WHERE intent->>'op'='dcd_settle' AND intent->>'ordId'=$1)`, ordKey).Scan(&haveSettle); err != nil {
		return err
	}
	if haveSettle {
		return nil
	}
	var haveBase bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fin_risk_decision
		WHERE intent->>'op'='dcd_baseline' AND intent->>'ordId'=$1)`, ordKey).Scan(&haveBase); err != nil {
		return err
	}
	if !haveBase {
		s.rej.Inc("dci_pre_epoch_skip") // 纪元前无基线=整单跳过零写
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	intent, _ := json.Marshal(map[string]any{
		"op": "dcd_settle", "kind": "transfer", "venue": "binance",
		"ccy": "", "amt": 0, "ordId": ordKey,
		"productId": p.Ref, "settleStatus": "VOID_PRE_EPOCH",
		"void_reason": "pre_epoch_history", "void_ccy": p.InvestCoin,
		"void_amt": p.SubAmt, "epoch": epoch, "settleDate": p.SettleDate,
		"venue_row": json.RawMessage(p.Raw)})
	var credID int64
	if err := tx.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES($1,'allow','transfer',1,'open') RETURNING id`, intent).Scan(&credID); err != nil {
		return err
	}
	occurred := p.SettleDate
	if occurred.IsZero() {
		occurred = epoch
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
		VALUES('dcd_in','binance',$1,$2,'binance:main',$3,'fin_risk_decision',$4)`,
		p.InvestCoin, p.SubAmt, credID, occurred); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// dciSettleStuckEsc 结算滞留显形：纪元内 SETTLED 仓 bookDCISettle 败且
// settleDate 距今>24h→升件一次（class=dci_settle_stuck scope=ordKey——
// 基线在册但结算腿不落=该基线仍计入策略敞口与部署分母，静默重试
// ~1 天锁死全系统开仓=本案实证；同 scope 未销不重升=30d 窗内未销抑）。
func (s *BinanceScanner) dciSettleStuckEsc(ctx context.Context, p BinanceDCIPosition, ordKey string, cause error) {
	if p.SettleDate.IsZero() || time.Since(p.SettleDate) <= 24*time.Hour {
		return
	}
	if _, err := escpost.Insert(ctx, s.pool, "dci_settle_stuck", ordKey,
		fmt.Sprintf("DCI 结算滞留>24h（ordKey=%s settleDate=%s 败=%v）——该基线仍计入策略敞口与部署分母",
			ordKey, p.SettleDate.UTC().Format(time.RFC3339), cause),
		30*24*time.Hour); err != nil {
		log.Printf("[ledger] binance DCI 滞留升件写败（ordKey=%s）: %v", ordKey, err)
	}
}
