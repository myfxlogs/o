// binance.go —— Binance 挖矿入金簿记件（O-47514：f2pool→币安 BTC 地址
// 打款全额落账、业主私下分 2/3 给合伙人——业主钦定口径不可改）。
// 账面硬契约：每笔 status=complete 新行→fin_cashflow owner_in 腿
// 金额=amount×1/3（业主份额=外部注资非经营收入非策略收益）；全额+份额
// 分劈可查（fin_partner_payable 伴生行携 full_amount/share='1/3'/
// txid/pool='f2pool'——注记-only=spec 拒收）；合伙人 2/3=应付份额台账
// （accrue 计提/settle 核销——应付=累计 2/3−已付可 reconcile）；
// 出金给合伙人划付=完成态出金腿核销应付（venue 不分目的地——歧义
// reconcile 面显形不猜）。BTC 不转 OKX；对冲另票不在本件。
package funding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/rejects"
)

// BinanceSrc binance 只读源（装配层=binanceexec——凭据缺席=读件 nil
// 让位静默非零报，同 DepositSrc 律）。
type BinanceSrc interface {
	DepositHistory(ctx context.Context, coin string) ([]BinanceDepositRow, error)
	WithdrawHistory(ctx context.Context, coin string) ([]BinanceWithdrawRow, error)
}

// BinanceDepositRow 充值史行（binanceexec 方言转件——cmd 装配层转换，
// 账本域不反向依赖交易域）。Status 服务端已滤完成态仍防御复核。
type BinanceDepositRow struct {
	Ref     string // 幂等键——txId 空回退 hisrec 行 id（内部划转形）
	Ccy     string
	Amt     float64
	Status  string
	Ts      time.Time
	Network string
	Address string
	Pool    string // 来源池注记（业主钦定 f2pool——hisrec 无池字段，
	// 按业主口径全额打款皆 f2pool 落账；链上盯件另票证据对拍）
	Raw json.RawMessage
}

// BinanceWithdrawRow 出金史行（完成态服务端滤+防御复核）。
type BinanceWithdrawRow struct {
	Ref     string // hisrec withdraw id
	Ccy     string
	Amt     float64
	Fee     float64
	Status  string
	Ts      time.Time
	Address string
	TxID    string
	Raw     json.RawMessage
}

// BinanceScanner binance 入金/出金巡检件（bnd-/bnw- bill 幂等+
// owner_in×1/3/owner_out+partner_payable accrue/settle 三行同事务——
// 半行=对账破账防）。
type BinanceScanner struct {
	pool   *pgxpool.Pool
	src    BinanceSrc
	rej    *rejects.Door
	venue  string
	coin   string
	acctID string // fin_account 账户域键（fin_0284 binance:main）
}

func NewBinanceScanner(pool *pgxpool.Pool, src BinanceSrc) *BinanceScanner {
	return &BinanceScanner{pool: pool, src: src,
		rej: rejects.New("binance_deposit", "write_err", "bad_binance_ccy",
			"bad_binance_amt", "pre_baseline", "dup_skip",
			"dci_read_err", "dci_write_err", "dci_pre_epoch_skip"),
		venue: "binance", coin: "BTC", acctID: "binance:main"}
}

// Scan 巡检一拍：完成态入金→owner_in×1/3+payable accrue×2/3；完成态
// 出金→owner_out 全额+payable settle 核销。已记过/读败=零行零告警
// （幂等切面；读败下拍重试）。
func (s *BinanceScanner) Scan(ctx context.Context) (int, error) {
	if s.src == nil {
		return 0, nil // 读件未挂（凭据缺席）——让位非误报
	}
	var baseline time.Time
	_ = s.pool.QueryRow(ctx, `SELECT GREATEST(COALESCE(min(occurred_at),now()),
			COALESCE((SELECT max(occurred_at) FROM fin_cashflow WHERE source_table='rebase_owner_decree'),'-infinity'::timestamptz))
		FROM fin_cashflow`).Scan(&baseline)
	n := 0
	deps, err := s.src.DepositHistory(ctx, s.coin)
	if err != nil {
		return n, err
	}
	for _, r := range deps {
		ok, err := s.bookDeposit(ctx, r, baseline)
		if err != nil {
			s.rej.Inc("write_err")
			log.Printf("[ledger] binance 入金行簿记败（ref=%s 跳过续扫）: %v", r.Ref, err)
			continue
		}
		if ok {
			n++
		}
	}
	wds, err := s.src.WithdrawHistory(ctx, s.coin)
	if err != nil {
		return n, err // 入金已落账——出金读败下拍重试（入金幂等不重）
	}
	for _, r := range wds {
		ok, err := s.bookWithdraw(ctx, r, baseline)
		if err != nil {
			s.rej.Inc("write_err")
			log.Printf("[ledger] binance 出金行簿记败（ref=%s 跳过续扫）: %v", r.Ref, err)
			continue
		}
		if ok {
			n++
		}
	}
	// O-49274：DCI 持仓段同拍挂尾（读件类型断言——源未实现 DCI 面=静默
	// 让位；读败只 log 不炸入金主径）。
	if ds, ok := s.src.(BinanceDCISrc); ok {
		s.scanDCI(ctx, ds)
	}
	return n, nil
}

// bookDeposit 入金行三写同事务：fin_venue_bill 源行（bnd-<ref> 幂等，
// bal_chg=venue 全额真值）→fin_cashflow owner_in=amount×1/3→
// fin_partner_payable accrue=+amount×2/3（UNIQUE(venue,ccy,kind,ref)
// 二道幂等闸——bill 孤儿恢复面）。
func (s *BinanceScanner) bookDeposit(ctx context.Context, r BinanceDepositRow, baseline time.Time) (bool, error) {
	if r.Status != "1" { // status=1 Success 完成态（服务端滤+防御复核同 deposit.go State=2 律）
		return false, nil
	}
	if !fundCcyOK(r.Ccy) {
		s.rej.Inc("bad_binance_ccy")
		return false, nil
	}
	if r.Amt <= 0 {
		s.rej.Inc("bad_binance_amt")
		return false, nil
	}
	if !r.Ts.After(baseline) {
		s.rej.Inc("pre_baseline") // 账基线前 venue 史=非基金注资不入账
		return false, nil
	}
	owner := r.Amt / 3
	partner := r.Amt * 2 / 3
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var srcID int64
	err = tx.QueryRow(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES($1,$2,'','ASSET',$3,'deposit','',$4,0,0,0,0,$5)
		ON CONFLICT (bill_id) DO NOTHING RETURNING id`,
		"bnd-"+r.Ref, r.Ts, r.Ccy, r.Amt, json.RawMessage(mustJSON(map[string]any{
			"ref": r.Ref, "txid": r.Ref, "full_amount": r.Amt,
			"owner_share": "1/3", "owner_amount": owner,
			"partner_share": "2/3", "partner_amount": partner,
			"pool": r.Pool, "network": r.Network, "address": r.Address,
			"venue_row": json.RawMessage(r.Raw),
		}))).Scan(&srcID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // 已记过——幂等切面不双记
	}
	if err != nil {
		return false, fmt.Errorf("bill 写: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
		VALUES('owner_in',$1,$2,$3,$4,$5,'fin_venue_bill',$6)`,
		s.venue, r.Ccy, owner, s.acctID, srcID, r.Ts); err != nil {
		return false, fmt.Errorf("cashflow 写: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fin_partner_payable
		(venue,ccy,kind,amount,full_amount,share,pool,ref,occurred_at)
		VALUES($1,$2,'accrue',$3,$4,'1/3',$5,$6,$7)
		ON CONFLICT (venue,ccy,kind,ref) DO NOTHING`,
		s.venue, r.Ccy, partner, r.Amt, r.Pool, r.Ref, r.Ts); err != nil {
		return false, fmt.Errorf("payable accrue 写: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	log.Printf("[ledger] binance 入金入账 ref=%s 全额%.8f %s→业主份额%.8f+应付%.8f（bill id=%d）",
		r.Ref, r.Amt, r.Ccy, owner, partner, srcID)
	return true, nil
}

// bookWithdraw 出金行两写同事务：fin_venue_bill 源行（bnw-<ref> 幂等）→
// fin_cashflow owner_out 全额+fin_partner_payable settle=−amount 核销
// 应付（venue 不分链上/内部/目的地——完成态全量记，合伙人划付歧义
// reconcile 面显形）。
func (s *BinanceScanner) bookWithdraw(ctx context.Context, r BinanceWithdrawRow, baseline time.Time) (bool, error) {
	if r.Status != "6" { // status=6 Completed 完成态（防御复核同上）
		return false, nil
	}
	if !fundCcyOK(r.Ccy) {
		s.rej.Inc("bad_binance_ccy")
		return false, nil
	}
	if r.Amt <= 0 {
		s.rej.Inc("bad_binance_amt")
		return false, nil
	}
	if !r.Ts.After(baseline) {
		s.rej.Inc("pre_baseline")
		return false, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var srcID int64
	err = tx.QueryRow(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES($1,$2,'','ASSET',$3,'withdraw','',$4,$5,0,0,0,$6)
		ON CONFLICT (bill_id) DO NOTHING RETURNING id`,
		"bnw-"+r.Ref, r.Ts, r.Ccy, -r.Amt, r.Fee,
		json.RawMessage(mustJSON(map[string]any{
			"ref": r.Ref, "txid": r.TxID, "amount": r.Amt, "fee": r.Fee,
			"address": r.Address, "venue_row": json.RawMessage(r.Raw),
		}))).Scan(&srcID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("bill 写: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
		VALUES('owner_out',$1,$2,$3,$4,$5,'fin_venue_bill',$6)`,
		s.venue, r.Ccy, r.Amt, s.acctID, srcID, r.Ts); err != nil {
		return false, fmt.Errorf("cashflow 写: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fin_partner_payable
		(venue,ccy,kind,amount,ref,occurred_at)
		VALUES($1,$2,'settle',$3,$4,$5)
		ON CONFLICT (venue,ccy,kind,ref) DO NOTHING`,
		s.venue, r.Ccy, -r.Amt, r.Ref, r.Ts); err != nil {
		return false, fmt.Errorf("payable settle 写: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	log.Printf("[ledger] binance 出金入账 ref=%s %.8f %s→owner_out+应付核销（bill id=%d）",
		r.Ref, r.Amt, r.Ccy, srcID)
	return true, nil
}

// PartnerPayable 应付余额读件（venue×ccy 有符号合计=累计 2/3−已付——
// money tree NAV 归属=全额余额−本值；reconcile 对拍面同消费）。
func PartnerPayable(ctx context.Context, pool *pgxpool.Pool, venue, ccy string) (float64, error) {
	var v float64
	err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0) FROM fin_partner_payable
		WHERE venue=$1 AND ccy=$2`, venue, ccy).Scan(&v)
	return v, err
}
