package funding

import (
	"context"
	"os"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func auditRedGate1209Reason(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

// 审计锚（audit/1209-evalenum）：rejected 评估行必须把机读拒因写进
// evidence.reason。marginShortEval 的借币证据闸当前只写 borrow_gate，
// 产线 7d 内 funding-hedge rejected 33 行 evidence.reason 为空，违背
// 「拒因写行（拒也计行）」枚举不变量。修复后本锚自然 GREEN。
func TestAuditMarginRejectCarriesEvidenceReason(t *testing.T) {
	auditRedGate1209Reason(t)
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"funding.margin_borrow_stale_hours": "2",
		"funding.margin_borrow_max_apr":     "1",
		"funding.margin_min_loan_usd":       "1000",
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
			VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, k, v); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(pool, cfg)
	e := r.marginShortEval(ctx, "AUDITNO-USDT-SWAP", -0.001, Params{})
	if e.Verdict != "rejected" || e.Reason == "" {
		t.Fatalf("夹具前提败：应得带 Reason 的 rejected，实得 verdict=%s reason=%q", e.Verdict, e.Reason)
	}
	if got, _ := e.Evidence["reason"].(string); got != e.Reason {
		t.Fatalf("rejected 评估卡 evidence.reason=%q，应机读载拒因 %q", got, e.Reason)
	}
}
