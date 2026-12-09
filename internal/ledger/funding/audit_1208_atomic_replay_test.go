package funding

import (
	"os"
	"testing"
	"time"
)

// 审计 RED（audit/1208-ledger-recon）：venue bill 源行→fin_cashflow 投影
// 必须原子或可重放。deposit/withdraw 已在 T-0149 钉同事务范式；account
// bills/asset bills 两径却先落 fin_venue_bill、后写 cashflow——投影写败
// 后源行已占幂等键，重放被 ON CONFLICT 吃掉，venue 真实现金流永久黑洞。
func TestAuditIngestProjectionFailureReplayable(t *testing.T) {
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
	ctx, pool := setup(t)
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION audit_block_cashflow() RETURNS trigger AS $$
		BEGIN
			IF NEW.kind='funding_settle' THEN RAISE EXCEPTION 'audit induced projection failure'; END IF;
			RETURN NEW;
		END $$ LANGUAGE plpgsql;
		DROP TRIGGER IF EXISTS audit_block_cashflow_trg ON fin_cashflow;
		CREATE TRIGGER audit_block_cashflow_trg BEFORE INSERT ON fin_cashflow
		FOR EACH ROW EXECUTE FUNCTION audit_block_cashflow()`); err != nil {
		t.Fatal(err)
	}
	nowMs := time.Now().UnixMilli()
	bill := Bill{BillID: "atomic174", SubType: "174", InstID: "BTC-USDT-SWAP", InstType: "SWAP",
		Ccy: "USDT", TsMs: nowMs, BalChg: 1.23, Raw: []byte(`{}`)}
	ing := NewIngester(pool, fakeSrc{pages: map[string][]Bill{"": {bill}}})
	if _, err := ing.Ingest(ctx); err == nil {
		t.Fatal("测试前置未成立：阻断触发器应使首轮投影写败")
	}
	var bills, cash int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM fin_venue_bill WHERE bill_id='atomic174'),
		(SELECT count(*) FROM fin_cashflow c JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id WHERE b.bill_id='atomic174')`).Scan(&bills, &cash); err != nil {
		t.Fatal(err)
	}
	if bills != 1 || cash != 0 {
		t.Fatalf("测试前置未成立：源行/投影=%d/%d（应 1/0）", bills, cash)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER audit_block_cashflow_trg ON fin_cashflow`); err != nil {
		t.Fatal(err)
	}
	// 正确语义：投影失败可重放（同事务原子∨投影恢复径）。现行实现源行
	// 已占幂等键，重放零投影=账单黑洞。
	if _, err := ing.Ingest(ctx); err != nil {
		t.Fatalf("恢复后重放不应失败: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		WHERE b.bill_id='atomic174' AND c.kind='funding_settle'`).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	if cash != 1 {
		t.Fatalf("投影写败后重放必须补上 cashflow：got=%d（源行已占幂等键=永久黑洞）", cash)
	}
}

// 同根异位：/asset/bills postPair 虽双腿同事务，但源行仍在事务外先落；
// 任一侧投影写败同样使整票永久不可重放。
func TestAuditAssetBillsProjectionFailureReplayable(t *testing.T) {
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
	ctx, pool := setup(t)
	seedBaseline(t, ctx, pool)
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION audit_block_cashflow() RETURNS trigger AS $$
		BEGIN
			IF NEW.kind='acct_transfer' THEN RAISE EXCEPTION 'audit induced projection failure'; END IF;
			RETURN NEW;
		END $$ LANGUAGE plpgsql;
		DROP TRIGGER IF EXISTS audit_block_cashflow_trg ON fin_cashflow;
		CREATE TRIGGER audit_block_cashflow_trg BEFORE INSERT ON fin_cashflow
		FOR EACH ROW EXECUTE FUNCTION audit_block_cashflow()`); err != nil {
		t.Fatal(err)
	}
	nowMs := time.Now().UnixMilli()
	bill := AssetBill{BillID: "asset75", Ccy: "USDT", TsMs: nowMs, BalChg: -100, Type: "75", Raw: []byte(`{}`)}
	ing := NewAssetBillIngester(pool, fakeAssetSrc{pages: map[string][]AssetBill{"": {bill}}})
	if _, err := ing.Ingest(ctx); err == nil {
		t.Fatal("测试前置未成立：阻断触发器应使首轮投影写败")
	}
	var bills, cash int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM fin_venue_bill WHERE bill_id='ab-asset75'),
		(SELECT count(*) FROM fin_cashflow c JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id WHERE b.bill_id='ab-asset75')`).Scan(&bills, &cash); err != nil {
		t.Fatal(err)
	}
	if bills != 1 || cash != 0 {
		t.Fatalf("测试前置未成立：源行/投影=%d/%d（应 1/0）", bills, cash)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER audit_block_cashflow_trg ON fin_cashflow`); err != nil {
		t.Fatal(err)
	}
	if _, err := ing.Ingest(ctx); err != nil {
		t.Fatalf("恢复后重放不应失败: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		WHERE b.bill_id='ab-asset75' AND c.kind='acct_transfer'`).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	if cash != 2 {
		t.Fatalf("投影写败后重放必须补上双腿：got=%d（源行已占幂等键=永久黑洞）", cash)
	}
}
