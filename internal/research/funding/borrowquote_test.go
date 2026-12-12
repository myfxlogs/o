package funding

import (
	"context"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestBorrowQuoteReadsFinPool(t *testing.T) {
	mdPool := testutil.PoolIsolated(t)
	finPool := testutil.PoolIsolated(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, mdPool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, finPool, "fin"); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"funding.margin_borrow_stale_hours": "6",
		"funding.margin_borrow_max_apr":     "0.5",
		"funding.margin_min_loan_usd":       "500",
	} {
		if _, err := mdPool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text))`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := finPool.Exec(ctx, `INSERT INTO md_margin_borrow(ccy,inst_id,mgn_mode,borrow_apr,max_loan,ts)
		VALUES('BTC','BTC-USDT','cross',0.05,1,now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := mdPool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),'okx','BTC-USDT',50000)`); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(mdPool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(mdPool, cfg)
	if _, why := r.borrowQuote(ctx, "BTC", "BTC-USDT-SWAP"); why != "borrow_evidence_pool_unattached" {
		t.Fatalf("未挂fin池 why=%q，须 fail-closed pool_unattached", why)
	}
	q, why := r.AttachFin(finPool).borrowQuote(ctx, "BTC", "BTC-USDT-SWAP")
	if why != "" {
		t.Fatalf("fin池证据应可读 why=%q", why)
	}
	if q.APR != 0.05 || q.MaxLoan != 1 || q.LoanUSD != 50000 {
		t.Fatalf("quote=%+v", q)
	}
}
