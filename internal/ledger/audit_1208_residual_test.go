package ledger

import (
	"context"
	"os"
	"testing"
)

// 审计 RED（audit/1208-ledger-recon）：earn_accrual_gap 的豁免账必须与
// 产生 Earn 应计残差的账同源。interest 是收入类公用 kind（DCD 息腿亦用），
// resolver 现按 venue+ccy 全吸，结构化产品利息会把 Earn 豁免额吹大，
// 对账真差被静默吞掉。
func TestAuditEarnAccrualGapExemptSourceCaliber(t *testing.T) {
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
	pool := trkFixture(t)
	ctx := context.Background()
	r := trkRunner(pool)
	seedResid(t, pool, "okx", "USDT", 10, "earn_accrual_gap", "okx:earn")
	// Earn 应计高水位径真源=md_account_events；只有 $3 应计入豁免。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(venue,ccy,kind,amount,account_id,source_ref,source_table,ts,occurred_at)
		VALUES('okx','USDT','interest',3,'okx:earn',1,'md_account_events',now(),now())`); err != nil {
		t.Fatal(err)
	}
	// DCD 结算息腿同 kind='interest' 但 source_table=fin_risk_decision、
	// 真实现金户=okx:funding（fin_0348 钦定）——不是 Earn 应计残差成分。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(venue,ccy,kind,amount,account_id,source_ref,source_table,ts,occurred_at)
		VALUES('okx','USDT','interest',4,'okx:funding',2,'fin_risk_decision',now(),now())`); err != nil {
		t.Fatal(err)
	}
	total, parts, err := r.trackedExempt(ctx, "okx", "USDT", "okx:earn")
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].Mode != "tracked" {
		t.Fatalf("豁免行 mode 错: %+v", parts)
	}
	if total != 3 {
		t.Fatalf("earn_accrual_gap 应只吸 Earn 应计源 $3，got=$%.4f（DCD interest 被吸入=豁免膨胀吞真差）", total)
	}
}
