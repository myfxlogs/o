package main

// binance_test.go —— O-47514 锚：binance 现货区归属折算。断言组：
// ①NAV 归属=全额余额−应付份额（fin_partner_payable 有符号合计）；
// ②venue 隔离——他 venue 应付行不混入 binance 归属；
// ③读件缺显形——live 读败→「读件缺」行→navBy 缺腿闸照挡不写 NAV。

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"o/internal/gen/dashboardv1"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestBinanceMoneyRowsOwnerAttribution(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 应付台账种子：accrue +2（3 BTC 入金 2/3 计提）+ settle −0.5（已付核销）
	// → payable=1.5；full=3 → 业主归属=1.5。okx 应付大额行=venue 隔离对照。
	for _, q := range []string{
		`INSERT INTO fin_partner_payable(venue,ccy,kind,amount,full_amount,share,pool,ref,occurred_at)
		 VALUES('binance','BTC','accrue',2,3,'1/3','f2pool','tx-anchor-a',now())`,
		`INSERT INTO fin_partner_payable(venue,ccy,kind,amount,full_amount,share,pool,ref,occurred_at)
		 VALUES('binance','BTC','settle',-0.5,NULL,NULL,NULL,'wd-anchor-1',now())`,
		`INSERT INTO fin_partner_payable(venue,ccy,kind,amount,full_amount,share,pool,ref,occurred_at)
		 VALUES('okx','BTC','accrue',999,0,NULL,NULL,'tx-anchor-x',now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	svc := coreService{pool: pool, binanceLive: func(context.Context) (map[string]float64, error) {
		return map[string]float64{"BTC": 3.0, "USDT": 100}, nil
	}}
	o := &dashboardv1.OverviewResponse{}
	svc.binanceMoneyRows(ctx, o)
	// BTC 行=全额3−应付1.5=业主归属1.5；USDT 在册余额非钦定域零行；
	// okx 999 应付不混入。
	var btcRow, usdtRow *dashboardv1.MoneyRow
	for _, m := range o.Money {
		switch m.GetCcy() {
		case "BTC":
			btcRow = m
		case "USDT":
			usdtRow = m
		}
	}
	if btcRow == nil {
		t.Fatalf("binance BTC 行缺: %+v", o.Money)
	}
	if btcRow.GetVenue() != "binance" || btcRow.GetSection() != "现货" {
		t.Fatalf("行域应 binance/现货: %+v", btcRow)
	}
	if math.Abs(btcRow.GetAmount()-1.5) > 1e-9 {
		t.Fatalf("BTC 归属应=全额3−应付1.5=1.5, got %.6f (label=%q)", btcRow.GetAmount(), btcRow.GetLabel())
	}
	if usdtRow != nil {
		t.Fatalf("USDT 非钦定域应零行（BTC-only 闸）: %+v", usdtRow)
	}
	if !strings.Contains(btcRow.GetLabel(), "应付") {
		t.Fatalf("label 应载全额/应付对账注: %q", btcRow.GetLabel())
	}
	// navBy 聚合=归属口径（BTC=1.5 非全额3——合伙人 2/3 剩份不入 NAV）。
	by, err := navBy(o)
	if err != nil {
		t.Fatalf("全腿齐应不拦: %v", err)
	}
	if by["BTC"] != 1.5 {
		t.Fatalf("NAV BTC 应=业主归属1.5（全额−应付）, got %+v", by)
	}
	if _, ok := by["USDT"]; ok {
		t.Fatalf("NAV 不应有 USDT 腿（BTC-only 闸）: %+v", by)
	}
}

// 负应付下限锚：payable=−2（核销超计提——合伙人预付/非分成出金歧义
// reconcile 面显形）→归属=全额不幻影放大；label 载有符号真值。
func TestBinanceMoneyRowsNegativePayable(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE fin_partner_payable`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_partner_payable
		(venue,ccy,kind,amount,ref,occurred_at)
		VALUES('binance','BTC','settle',-2,'wd-neg-anchor',now())`); err != nil {
		t.Fatal(err)
	}
	svc := coreService{pool: pool, binanceLive: func(context.Context) (map[string]float64, error) {
		return map[string]float64{"BTC": 5.0}, nil
	}}
	o := &dashboardv1.OverviewResponse{}
	svc.binanceMoneyRows(ctx, o)
	if len(o.Money) != 1 {
		t.Fatalf("应一 BTC 行: %+v", o.Money)
	}
	if math.Abs(o.Money[0].GetAmount()-5.0) > 1e-9 {
		t.Fatalf("负应付归属应=全额5（下限0防幻影+2）, got %.6f", o.Money[0].GetAmount())
	}
	if !strings.Contains(o.Money[0].GetLabel(), "应付-2.00000000") {
		t.Fatalf("label 应载有符号应付真值 −2: %q", o.Money[0].GetLabel())
	}
}

func TestBinanceMoneyRowsDegrade(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// ①凭据缺席（binanceLive=nil）→零行让位不显缺（venue 未接入语义）。
	svcNil := coreService{pool: pool}
	o := &dashboardv1.OverviewResponse{}
	svcNil.binanceMoneyRows(ctx, o)
	if len(o.Money) != 0 {
		t.Fatalf("未接入应零行: %+v", o.Money)
	}
	// ②活读败→「读件缺」显形行+navBy 缺腿闸照挡（不假零不藏）。
	svcBad := coreService{pool: pool, binanceLive: func(context.Context) (map[string]float64, error) {
		return nil, errors.New("sign reject -2015")
	}}
	o2 := &dashboardv1.OverviewResponse{}
	svcBad.binanceMoneyRows(ctx, o2)
	if len(o2.Money) != 1 || o2.Money[0].GetNote() == "" {
		t.Fatalf("读败应一「读件缺」行: %+v", o2.Money)
	}
	if _, err := navBy(o2); err == nil || !strings.Contains(err.Error(), "现货/读件缺") {
		t.Fatalf("读件缺腿应照挡 NAV: %v", err)
	}
}
