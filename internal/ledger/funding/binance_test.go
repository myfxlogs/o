// binance_test.go —— O-47514 锚测：入金×1/3 分劈+txid 幂等+出金核销
// 应付+pre-baseline 闸（spec 钦定四锚之簿记三件——verifyCEX/NAV 在
// cmd/core 面另锚）。
package funding

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeBinanceSrc struct {
	deps []BinanceDepositRow
	wds  []BinanceWithdrawRow
}

func (f fakeBinanceSrc) DepositHistory(context.Context, string) ([]BinanceDepositRow, error) {
	return f.deps, nil
}
func (f fakeBinanceSrc) WithdrawHistory(context.Context, string) ([]BinanceWithdrawRow, error) {
	return f.wds, nil
}

func setupBinance(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx, pool := setup(t)
	if _, err := pool.Exec(ctx, "TRUNCATE fin_partner_payable"); err != nil {
		t.Fatal(err)
	}
	return ctx, pool
}

var binanceNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

// 锚①：amount=3 BTC 入金→owner_in 腿=1 BTC（×1/3 业主份额）+payable
// accrue=+2 BTC（合伙人 2/3 应付）——同事务三行齐；bill.raw 携
// full_amount/share/txid/pool 可查字段（注记-only=spec 拒收实证）。
func TestBinanceDepositThirdSplit(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	src := fakeBinanceSrc{deps: []BinanceDepositRow{{
		Ref: "txabc123", Ccy: "BTC", Amt: 3, Status: "1", Ts: binanceNow,
		Network: "BTC", Address: "bc1q...", Pool: "f2pool",
		Raw: json.RawMessage(`{"id":1}`),
	}}}
	sc := NewBinanceScanner(pool, src)
	n, err := sc.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("入金应落 1 行: %d", n)
	}
	var amt float64
	var ccy, kind, acct string
	if err := pool.QueryRow(ctx, `SELECT amount,ccy,kind,account_id FROM fin_cashflow
		WHERE venue='binance' AND source_table='fin_venue_bill'`).Scan(&amt, &ccy, &kind, &acct); err != nil {
		t.Fatalf("owner_in 腿缺: %v", err)
	}
	if kind != "owner_in" || ccy != "BTC" || acct != "binance:main" || amt != 1 {
		t.Fatalf("owner_in 腿形错 kind=%s ccy=%s acct=%s amt=%v（应 owner_in/BTC/binance:main/1）", kind, ccy, acct, amt)
	}
	var pay, full float64
	var share, pool2, ref string
	if err := pool.QueryRow(ctx, `SELECT amount,full_amount,share,pool,ref
		FROM fin_partner_payable WHERE venue='binance' AND kind='accrue'`).Scan(&pay, &full, &share, &pool2, &ref); err != nil {
		t.Fatalf("payable accrue 缺: %v", err)
	}
	if pay != 2 || full != 3 || share != "1/3" || pool2 != "f2pool" || ref != "txabc123" {
		t.Fatalf("payable 行形错 pay=%v full=%v share=%s pool=%s ref=%s", pay, full, share, pool2, ref)
	}
	// bill.raw 可查字段锚（spec：全额+份额分劈可查非 note 散文）。
	var rawFields int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_bill b
		WHERE b.bill_id='bnd-txabc123'
		  AND b.raw->>'full_amount' IS NOT NULL
		  AND b.raw->>'txid'='txabc123'
		  AND b.raw->>'pool'='f2pool'`).Scan(&rawFields)
	if rawFields != 1 {
		t.Fatalf("bill.raw 可查字段缺（full_amount/txid/pool 应在 raw jsonb）")
	}
	// 锚②：同 txid 重扫→零重账（bill 幂等+payable UNIQUE 双闸）。
	n2, _ := sc.Scan(ctx)
	if n2 != 0 {
		t.Fatalf("同 txid 重扫应零重账: %d", n2)
	}
	var flows, pays int
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM fin_cashflow WHERE venue='binance'").Scan(&flows)
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM fin_partner_payable").Scan(&pays)
	if flows != 1 || pays != 1 {
		t.Fatalf("重扫后 cashflow=%d payable=%d 应 1/1", flows, pays)
	}
}

// 锚③：出金核销应付——入金 3（应付+2）后出金 2 BTC→owner_out 全额 2+
// payable settle −2→应付余额=0 reconcile 闭合；出金重扫不双核销。
func TestBinanceWithdrawSettlesPayable(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	src := fakeBinanceSrc{
		deps: []BinanceDepositRow{{
			Ref: "txdep1", Ccy: "BTC", Amt: 3, Status: "1", Ts: binanceNow.Add(-time.Hour),
			Pool: "f2pool", Raw: json.RawMessage(`{}`),
		}},
		wds: []BinanceWithdrawRow{{
			Ref: "wd001", Ccy: "BTC", Amt: 2, Fee: 0.0001, Status: "6",
			Ts: binanceNow, Address: "bc1qpartner", TxID: "0xout",
			Raw: json.RawMessage(`{}`),
		}},
	}
	sc := NewBinanceScanner(pool, src)
	n, err := sc.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("入金+出金应落 2 行: %d", n)
	}
	pay, err := PartnerPayable(ctx, pool, "binance", "BTC")
	if err != nil {
		t.Fatal(err)
	}
	if pay != 0 {
		t.Fatalf("应付余额应=0（3×2/3−2 已付）: %v", pay)
	}
	var outAmt float64
	var kind string
	if err := pool.QueryRow(ctx, `SELECT amount,kind FROM fin_cashflow
		WHERE venue='binance' AND kind='owner_out'`).Scan(&outAmt, &kind); err != nil {
		t.Fatalf("owner_out 腿缺: %v", err)
	}
	if outAmt != 2 {
		t.Fatalf("owner_out 应=出金全额 2: %v", outAmt)
	}
	// 重扫零双账（bnw- 幂等）。
	n2, _ := sc.Scan(ctx)
	if n2 != 0 {
		t.Fatalf("重扫应零重账: %d", n2)
	}
}

// 锚④：pre-baseline+非完成态+形坏额滤除——零写零腿。
func TestBinanceScanGates(t *testing.T) {
	ctx, pool := setupBinance(t)
	seedBaseline(t, ctx, pool)
	preTs := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC) // 基线 2026-10-24 前
	src := fakeBinanceSrc{
		deps: []BinanceDepositRow{
			{Ref: "pre1", Ccy: "BTC", Amt: 1, Status: "1", Ts: preTs, Pool: "f2pool"},
			{Ref: "pend1", Ccy: "BTC", Amt: 1, Status: "0", Ts: binanceNow, Pool: "f2pool"}, // pending 非完成
			{Ref: "bad1", Ccy: "BTC", Amt: 0, Status: "1", Ts: binanceNow, Pool: "f2pool"},  // 零额
			{Ref: "badccy", Ccy: "btc!", Amt: 1, Status: "1", Ts: binanceNow, Pool: "f2pool"},
		},
		wds: []BinanceWithdrawRow{
			{Ref: "wdpre", Ccy: "BTC", Amt: 1, Status: "6", Ts: preTs},
			{Ref: "wdproc", Ccy: "BTC", Amt: 1, Status: "4", Ts: binanceNow}, // processing 非完成
		},
	}
	sc := NewBinanceScanner(pool, src)
	n, _ := sc.Scan(ctx)
	if n != 0 {
		t.Fatalf("全闸滤除应零落账: %d", n)
	}
	var bills, flows int
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM fin_venue_bill WHERE bill_id LIKE 'bn%'").Scan(&bills)
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM fin_cashflow WHERE venue='binance'").Scan(&flows)
	if bills != 0 || flows != 0 {
		t.Fatalf("滤除行应零 bill/cashflow: bills=%d flows=%d", bills, flows)
	}
}
