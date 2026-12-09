package ledger

// O-70850 审计#85598 修复期永久回归锚（无 AUDIT_RED 闸——同构于
// audit_1208_residual_test.go 但常跑）：earn_accrual_gap 豁免只聚合
// md_account_events Earn 高水位应计源——kind='interest' 公用 kind
// 跨源复用（DCD 息腿 fin_risk_decision/okx:funding）不得混入吞真差。

import (
	"context"
	"testing"
)

func TestEarnGapExemptSourceCaliber(t *testing.T) {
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
