package ledger

// transit_stuck_test.go —— O-53334② 滞留升件锚（拆件：直调
// transitStuckCheck 新符号——旧码证红时本件摘出防编译败）。

import (
	"testing"
)

func TestTransitStuckEsc(t *testing.T) {
	ctx, r := setup(t)
	// 未结清在途净额锚：acct_transfer 净 -150 最老腿 25h→transit_stuck。
	for _, e := range []Entry{
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: -150, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 40, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	// 最老腿时戳改写（Post 落 now()——测试须陈态腿）。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow SET ts=now()-interval '25 hours'
		WHERE kind='acct_transfer' AND amount=-150`); err != nil {
		t.Fatal(err)
	}
	r.transitStuckCheck(ctx, 0.5)
	if n := escN(t, ctx, r, "transit_stuck_okx_USDT"); n == 0 {
		t.Fatal("滞留净额过窗应升件 transit_stuck_okx_USDT")
	}
}

func TestTransitFreshNoEsc(t *testing.T) {
	ctx, r := setup(t)
	// 同窗未结净额但腿新（<24h 截止窗内）→不升件（在途正常态）。
	for _, e := range []Entry{
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: -150, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 40, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	r.transitStuckCheck(ctx, 0.5)
	if n := escN(t, ctx, r, "transit_stuck_okx_USDT"); n != 0 {
		t.Fatalf("窗内在途不应升件 esc=%d", n)
	}
	// 配对守恒腿净额自抵零——过窗亦零升件。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow SET ts=now()-interval '25 hours'
		WHERE kind='acct_transfer'`); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Entry{
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 110, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow SET ts=now()-interval '25 hours'
		WHERE kind='acct_transfer' AND amount=110`); err != nil {
		t.Fatal(err)
	}
	// 净额 -150+40+110=0→零升件（守恒对全结清）。
	r.transitStuckCheck(ctx, 0.5)
	if n := escN(t, ctx, r, "transit_stuck_okx_USDT"); n != 0 {
		t.Fatalf("结清净额过窗不应升件 esc=%d", n)
	}
}
