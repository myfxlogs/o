package ledger

import (
	"context"
	"testing"
)

// 工单#68901 验收锚：ord11448262 形 DCD 锁仓与 funding/dcd/earn 三户
// 分解同口径咬合——现金腿归资金来源/回款户，dcd 户只持锁仓基线分量。
// 阳性： venue funding/dcd 实读与账户级 net 全平→ledger_diff_okx_BTC 零误火；
// 阴性： funding 真被挪走 0.0001BTC→残差折价超容差仍升件。
func TestReconDcdLockedAssetAccountSplit(t *testing.T) {
	pool := trkFixture(t)
	ctx := context.Background()
	r := trkRunner(pool)
	for _, q := range []string{
		`DELETE FROM fin_position_domain`,
		`DELETE FROM fin_cashflow`,
		`DELETE FROM fin_risk_decision`,
		`DELETE FROM fin_known_residual`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var baseID, settleID int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES('{"op":"dcd_baseline","ordId":"11448262","venue":"okx","ccy":"BTC","amt":0.0207,"kind":"transfer"}','allow','transfer',1,'open')
		RETURNING id`).Scan(&baseID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES('{"op":"dcd_settle","ordId":"11594773","venue":"okx","ccy":"BTC","amt":0.00076249,"kind":"transfer"}','allow','transfer',1,'open')
		RETURNING id`).Scan(&settleID); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Entry{
		{Kind: "deposit", Venue: "okx", Ccy: "BTC", Amount: 0.02, SourceRef: 439722036, SourceTable: "fin_venue_bill", AccountID: "okx:funding"},
		{Kind: "dcd_out", Venue: "okx", Ccy: "BTC", Amount: -0.02, SourceRef: baseID, SourceTable: "fin_risk_decision", AccountID: "okx:funding"},
		{Kind: "dcd_in", Venue: "okx", Ccy: "BTC", Amount: 0.00075758, SourceRef: settleID, SourceTable: "fin_risk_decision", AccountID: "okx:funding"},
		{Kind: "interest", Venue: "okx", Ccy: "BTC", Amount: 0.00000491, SourceRef: settleID, SourceTable: "fin_risk_decision", AccountID: "okx:funding"},
	} {
		if _, err := Post(ctx, pool, e); err != nil {
			t.Fatalf("Post %+v: %v", e, err)
		}
	}
	wl, parked, dcdBase, nativeBase, err := ReconSets(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	ven := map[[2]string]float64{
		{"okx:funding", "BTC"}: 0.00076249,
		{"okx:dcd", "BTC"}:     0.0207,
	}
	accts, err := AccountRows(ctx, pool, "active")
	if err != nil {
		t.Fatal(err)
	}
	rows := r.reconRows(ctx, accts, ven, nil, wl, parked, dcdBase, nativeBase)
	byKey := map[[2]string]reconRow{}
	for _, x := range rows {
		byKey[[2]string{x.acct, x.ccy}] = x
	}
	funding, ok := byKey[[2]string{"okx:funding", "BTC"}]
	if !ok || Diff(funding.net, funding.eq) != 0 {
		t.Fatalf("funding/BTC 未平: %+v ok=%v", funding, ok)
	}
	dcd, ok := byKey[[2]string{"okx:dcd", "BTC"}]
	if !ok || Diff(dcd.net, dcd.eq) != 0 {
		t.Fatalf("dcd/BTC 锁仓分量未平: %+v ok=%v", dcd, ok)
	}
	// dcd 户现金腿净额=0，锁仓全部由 baseline 分量贡献（读面分解判据）。
	var dcdCF float64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_cashflow
		WHERE account_id='okx:dcd' AND ccy='BTC'`).Scan(&dcdCF); err != nil {
		t.Fatal(err)
	}
	if dcdCF != 0 || dcdBase[[2]string{"okx", "BTC"}] != 0.0207 {
		t.Fatalf("dcd 户分解失真: cashflow=%v baseline=%v", dcdCF, dcdBase)
	}
	if earn, ok := byKey[[2]string{"okx:earn", "BTC"}]; ok && Diff(earn.net, earn.eq) != 0 {
		t.Fatalf("earn/BTC 应零平: %+v", earn)
	}
	if err := r.reconAccounts(ctx, ven, nil, wl, parked, dcdBase, nativeBase, 0.5); err != nil {
		t.Fatal(err)
	}
	if n := r.rej.Snapshot()["ledger/diff_alert"]; n != 0 {
		t.Fatalf("ord11448262 LIVE 正夹具误火 diff_alert=%d", n)
	}
	var escN int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='ledger_diff_okx_BTC'`).Scan(&escN); err != nil {
		t.Fatal(err)
	}
	if escN != 0 {
		t.Fatalf("ord11448262 LIVE 正夹具误升 ledger_diff_okx_BTC n=%d", escN)
	}

	// 阴性：funding 真被挪走 0.0001BTC——账本净不变、venue 实读减少，
	// 0.0001×90000=$9 超容差，必须升件（锁仓分量不吞真差）。
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),'okx','BTC-USDT',90000)`); err != nil {
		t.Fatal(err)
	}
	ven[[2]string{"okx:funding", "BTC"}] = 0.00066249
	if err := r.reconAccounts(ctx, ven, nil, wl, parked, dcdBase, nativeBase, 0.5); err != nil {
		t.Fatal(err)
	}
	if n := r.rej.Snapshot()["ledger/diff_alert"]; n == 0 {
		t.Fatal("funding 挪走 0.0001BTC 阴测未报警——锁仓分量吞真差")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='ledger_diff_okx_BTC'`).Scan(&escN); err != nil {
		t.Fatal(err)
	}
	if escN == 0 {
		t.Fatal("funding 挪走 0.0001BTC 阴测升件缺席")
	}
}
