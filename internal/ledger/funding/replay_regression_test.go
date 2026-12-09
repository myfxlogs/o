package funding

// O-70850 审计#85597 修复期永久回归锚（无 AUDIT_RED 闸——同构于
// audit_1208_atomic_replay_test.go 但常跑）：venue bill 源行占幂等键后
// 投影写败，重放必须补写 cashflow——acct/asset 双径同根。

import (
	"testing"
	"time"
)

// acct bills：投影写败→触发器撤→Ingest 重放补写（黑洞伤自愈）。
func TestReplayHealsAcctBillProjectionGap(t *testing.T) {
	ctx, pool := setup(t)
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION audit_block_cf() RETURNS trigger AS $$
		BEGIN
			IF NEW.kind='funding_settle' THEN RAISE EXCEPTION 'induced projection failure'; END IF;
			RETURN NEW;
		END $$ LANGUAGE plpgsql;
		DROP TRIGGER IF EXISTS audit_block_cf_trg ON fin_cashflow;
		CREATE TRIGGER audit_block_cf_trg BEFORE INSERT ON fin_cashflow
		FOR EACH ROW EXECUTE FUNCTION audit_block_cf()`); err != nil {
		t.Fatal(err)
	}
	nowMs := time.Now().UnixMilli()
	bill := Bill{BillID: "replay-acct-1", SubType: "174", InstID: "BTC-USDT-SWAP",
		InstType: "SWAP", Ccy: "USDT", TsMs: nowMs, BalChg: 1.23, Raw: []byte(`{}`)}
	ing := NewIngester(pool, fakeSrc{pages: map[string][]Bill{"": {bill}}})
	if _, err := ing.Ingest(ctx); err == nil {
		t.Fatal("前置未成立：阻断触发器应使首轮投影写败")
	}
	var bills, cash int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM fin_venue_bill WHERE bill_id='replay-acct-1'),
		(SELECT count(*) FROM fin_cashflow c JOIN fin_venue_bill b
		  ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		  WHERE b.bill_id='replay-acct-1')`).Scan(&bills, &cash); err != nil {
		t.Fatal(err)
	}
	if bills != 1 || cash != 0 {
		t.Fatalf("前置未成立：源行/投影=%d/%d（应 1/0）", bills, cash)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER audit_block_cf_trg ON fin_cashflow`); err != nil {
		t.Fatal(err)
	}
	if _, err := ing.Ingest(ctx); err != nil {
		t.Fatalf("恢复后重放不应失败: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		WHERE b.bill_id='replay-acct-1' AND c.kind='funding_settle'`).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	if cash != 1 {
		t.Fatalf("重放必须补上 cashflow：got=%d", cash)
	}
	// 三重幂等：再重放=子行在册零写不双计。
	if _, err := ing.Ingest(ctx); err != nil {
		t.Fatalf("三重重放不应失败: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		WHERE b.bill_id='replay-acct-1'`).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	if cash != 1 {
		t.Fatalf("三重重放双计：got=%d（应恒 1）", cash)
	}
}

// asset bills：postPair 双腿写败→重放补双腿（同根异位）。
func TestReplayHealsAssetBillProjectionGap(t *testing.T) {
	ctx, pool := setup(t)
	seedBaseline(t, ctx, pool)
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION audit_block_cf() RETURNS trigger AS $$
		BEGIN
			IF NEW.kind='acct_transfer' THEN RAISE EXCEPTION 'induced projection failure'; END IF;
			RETURN NEW;
		END $$ LANGUAGE plpgsql;
		DROP TRIGGER IF EXISTS audit_block_cf_trg ON fin_cashflow;
		CREATE TRIGGER audit_block_cf_trg BEFORE INSERT ON fin_cashflow
		FOR EACH ROW EXECUTE FUNCTION audit_block_cf()`); err != nil {
		t.Fatal(err)
	}
	nowMs := time.Now().UnixMilli()
	bill := AssetBill{BillID: "replay-asset-1", Ccy: "USDT", TsMs: nowMs,
		BalChg: -100, Type: "75", Raw: []byte(`{}`)}
	ing := NewAssetBillIngester(pool, fakeAssetSrc{pages: map[string][]AssetBill{"": {bill}}})
	if _, err := ing.Ingest(ctx); err == nil {
		t.Fatal("前置未成立：阻断触发器应使首轮投影写败")
	}
	var bills, cash int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM fin_venue_bill WHERE bill_id='ab-replay-asset-1'),
		(SELECT count(*) FROM fin_cashflow c JOIN fin_venue_bill b
		  ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		  WHERE b.bill_id='ab-replay-asset-1')`).Scan(&bills, &cash); err != nil {
		t.Fatal(err)
	}
	if bills != 1 || cash != 0 {
		t.Fatalf("前置未成立：源行/投影=%d/%d（应 1/0）", bills, cash)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER audit_block_cf_trg ON fin_cashflow`); err != nil {
		t.Fatal(err)
	}
	if _, err := ing.Ingest(ctx); err != nil {
		t.Fatalf("恢复后重放不应失败: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		WHERE b.bill_id='ab-replay-asset-1' AND c.kind='acct_transfer'`).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	if cash != 2 {
		t.Fatalf("重放必须补上双腿：got=%d", cash)
	}
	// 三重幂等不双计。
	if _, err := ing.Ingest(ctx); err != nil {
		t.Fatalf("三重重放不应失败: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		WHERE b.bill_id='ab-replay-asset-1'`).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	if cash != 2 {
		t.Fatalf("三重重放双计：got=%d（应恒 2）", cash)
	}
}

// 日扫径：ReprojectMissingAsset 对 ab- 无子行源行补写+合法空如实计。
func TestReprojectMissingAssetSweep(t *testing.T) {
	ctx, pool := setup(t)
	seedBaseline(t, ctx, pool)
	nowMs := time.Now().Add(-time.Minute).UnixMilli()
	// 直插源行模拟历史黑洞伤（绕过 ingest——投影缺口态）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES('ab-sweep-1',$1,'','ASSET','USDT','75','',-60,0,0,0,0,'{}')`,
		time.UnixMilli(nowMs).UTC()); err != nil {
		t.Fatal(err)
	}
	// 合法空：type=1 deposit 显式排除——扫到也应 Empty 非 Healed。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES('ab-sweep-2',$1,'','ASSET','USDT','1','',500,0,0,0,0,'{}')`,
		time.UnixMilli(nowMs).UTC()); err != nil {
		t.Fatal(err)
	}
	aing := NewAssetBillIngester(pool, nil)
	st, err := aing.ReprojectMissingAsset(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st.Scanned != 2 || st.Healed != 1 || st.Empty != 1 || st.Failed != 0 {
		t.Fatalf("日扫统计错: %+v（应 scanned=2 healed=1 empty=1 failed=0）", st)
	}
	var legs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow c
		JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND c.source_ref=b.id
		WHERE b.bill_id='ab-sweep-1'`).Scan(&legs); err != nil {
		t.Fatal(err)
	}
	if legs != 2 {
		t.Fatalf("type75 应补双腿：got=%d", legs)
	}
}
