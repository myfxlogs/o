package ledger

// opening_test.go —— O-47356 开张立账锚测：新开户零簿记行首读
// equity→owner_in 一次性落；幂等（有行不重复）；有腿户/零 equity
// 不落——既有差仍归对账告警径不自动吞。

import (
	"testing"
)

func TestEnsureOpeningBooksOnce(t *testing.T) {
	ctx, r := setup(t)
	pool := r.pool
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_account(account_id,venue,account_no,ccy,sub_type,state)
		 VALUES('xtest:42','xtest','42','USD','main','active')`); err != nil {
		t.Fatal(err)
	}
	// 首读 equity=1000 → owner_in 一次性开账。
	if err := EnsureOpening(ctx, pool, "xtest:42", 1000); err != nil {
		t.Fatal(err)
	}
	// 幂等：二调同户不再落行。
	if err := EnsureOpening(ctx, pool, "xtest:42", 1000); err != nil {
		t.Fatal(err)
	}
	var n int
	var amt float64
	var st, at string
	if err := pool.QueryRow(ctx,
		`SELECT count(*),max(amount),max(source_table),max(account_id)
		 FROM fin_cashflow WHERE account_id='xtest:42' AND kind='owner_in'`).
		Scan(&n, &amt, &st, &at); err != nil {
		t.Fatal(err)
	}
	if n != 1 || amt != 1000 || st != "ops_event" || at != "xtest:42" {
		t.Fatalf("owner_in 行形错 n=%d amt=%v st=%s at=%s", n, amt, st, at)
	}
	// 审计锚行同落（source_ref 可溯）。
	var ev int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='O-47356' AND esc_scope='xtest:42'`).
		Scan(&ev); err != nil {
		t.Fatal(err)
	}
	if ev != 1 {
		t.Fatalf("审计锚行缺 ev=%d", ev)
	}
}

func TestEnsureOpeningSkipsNonPristine(t *testing.T) {
	ctx, r := setup(t)
	pool := r.pool
	for _, a := range []string{"xtest:43", "xtest:44", "xtest:45"} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO fin_account(account_id,venue,account_no,ccy,sub_type,state)
			 VALUES($1,'xtest',split_part($1,':',2),'USD','main','active')`, a); err != nil {
			t.Fatal(err)
		}
	}
	// 有腿户（预置一行 fee）——开张缺口不自动吞，仍归对账告警径。
	if _, err := Post(ctx, pool, Entry{Kind: "fee", Venue: "xtest", Ccy: "USD",
		Amount: -1, SourceRef: 1, SourceTable: "t", AccountID: "xtest:43"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		acct   string
		equity float64
	}{
		{"xtest:43", 500}, // 有腿户 equity≠0——不落
		{"xtest:44", 0},   // 零 equity——不落
		{"xtest:45", -50}, // 负 equity——不落（负值开账=owner_out 语义非本件）
		{"", 100},         // 空 account_id——不落
	} {
		if err := EnsureOpening(ctx, pool, c.acct, c.equity); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_cashflow WHERE kind='owner_in' AND venue='xtest'`).
		Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("非 pristine/零值户不应落 owner_in n=%d", n)
	}
}
