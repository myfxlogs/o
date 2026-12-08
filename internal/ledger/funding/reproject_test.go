package funding

// reproject_test.go —— O-70820 重投影核销锚：黑洞伤（源行已落现金流
// 未投影）窗内重投影补写腿；合法空（划转排除）计数不修；他源覆盖
// 闸防双计；幂等重入零写。

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func insBill(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	billID, instID, instType, ccy, typ, sub string,
	balChg, fee float64, ts time.Time) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,0,$8,1,'{}') RETURNING id`,
		billID, ts, instID, instType, ccy, typ, sub, balChg, fee).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReprojectMissingHealsBlackhole(t *testing.T) {
	ctx, pool := setup(t)
	ts := time.Now().Add(-time.Hour).UTC().Truncate(time.Millisecond)
	// 黑洞伤：SPOT OKB-USDT 买腿源行在、cashflow 无子行（O-70820 实证同型）。
	id := insBill(t, ctx, pool, "bill-okb-1", "OKB-USDT", "SPOT", "OKB",
		"2", "1", 0.319422, 0, ts)
	ing := NewIngester(pool, fakeSrc{})
	st, err := ing.ReprojectMissing(ctx, ts.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st.Scanned != 1 || st.Healed != 1 || st.Empty != 0 || st.Failed != 0 {
		t.Fatalf("黑洞伤应 healed=1: %+v", st)
	}
	var kind string
	var amt float64
	var ref int64
	err = pool.QueryRow(ctx, `SELECT kind,amount,source_ref FROM fin_cashflow
		WHERE source_table='fin_venue_bill' AND source_ref=$1`, id).
		Scan(&kind, &amt, &ref)
	if err != nil {
		t.Fatalf("补写腿缺: %v", err)
	}
	if kind != "spot_buy" || amt != 0.319422 || ref != id {
		t.Fatalf("腿形错: %s %.6f ref=%d", kind, amt, ref)
	}
	// 幂等重入——有子行出集，零写。
	st2, err := ing.ReprojectMissing(ctx, ts.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st2.Scanned != 0 {
		t.Fatalf("重入应零扫描: %+v", st2)
	}
}

func TestReprojectMissingEmptyAndCovered(t *testing.T) {
	ctx, pool := setup(t)
	ts := time.Now().Add(-time.Hour).UTC().Truncate(time.Millisecond)
	// 合法空：type1 sub11 划转入腿——分派排除零写（transfer 对家腿另径）。
	insBill(t, ctx, pool, "bill-tr-1", "", "", "USDT", "1", "11", 100, 0, ts)
	// 他源覆盖：ETH 原生买腿同额腿已由 fin_order_leg 入账——重投影=双计禁。
	ethID := insBill(t, ctx, pool, "bill-eth-1", "ETH-USDT", "SPOT", "ETH",
		"2", "1", 0.5, 0, ts)
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
		VALUES('spot_buy','okx','ETH',0.5,777,'fin_order_leg',$1)`, ts); err != nil {
		t.Fatal(err)
	}
	ing := NewIngester(pool, fakeSrc{})
	st, err := ing.ReprojectMissing(ctx, ts.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st.Scanned != 2 || st.Healed != 0 || st.Empty != 2 || st.Failed != 0 {
		t.Fatalf("划转空+覆盖跳应 empty=2: %+v", st)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE source_table='fin_venue_bill' AND source_ref=$1`, ethID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("覆盖腿不应补写: %d", n)
	}
}

func TestReprojectMissingWindowBound(t *testing.T) {
	ctx, pool := setup(t)
	old := time.Now().Add(-30 * 24 * time.Hour).UTC().Truncate(time.Millisecond)
	insBill(t, ctx, pool, "bill-old-1", "OKB-USDT", "SPOT", "OKB",
		"2", "1", 1.0, 0, old)
	ing := NewIngester(pool, fakeSrc{})
	// 72h 窗——30d 前遗产源行出集不修（遗产分类只报）。
	st, err := ing.ReprojectMissing(ctx, time.Now().Add(-72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st.Scanned != 0 {
		t.Fatalf("窗外遗产不应扫描: %+v", st)
	}
}
