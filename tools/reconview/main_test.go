package main

// TestReconviewAccountScope —— 工单#53947 验收钉：reconview 账户级
// 组账+白名单/豁免账户精确与 Runner.reconAccounts 同口径。
// 钉面：①行键=account_id 非裸 venue（旧版 venue×ccy 病灶形不复）；
// ②wl[k] 账户级键中——okx:trading/earn 行 inWL=true（旧版永假=
// 「白名单外—不报」全量误印根因）；③parked 组件 venue 级键归 earn
// 户（compAccount 归户）；④豁免账户精确——earn 户静态行不漏进
// trading 户扣减；⑤qty 币量豁免不进 USD 额；⑥earn_accrual_gap
// 现算跟踪值（未破带）。

import (
	"context"
	"testing"
	"time"

	"o/internal/ledger"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestReconviewAccountScope(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for _, tbl := range []string{"fin_cashflow", "fin_known_residual", "fin_account"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+tbl); err != nil {
			t.Fatal(err)
		}
	}
	// 账户册：okx 三子户+mt5 main 户。
	for _, a := range [][3]string{
		{"okx:trading", "okx", "trading"}, {"okx:funding", "okx", "funding"},
		{"okx:earn", "okx", "earn"}, {"mt5:999", "mt5", "main"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_account(account_id,venue,sub_type,ccy)
			VALUES($1,$2,$3,'USDT')`, a[0], a[1], a[2]); err != nil {
			t.Fatal("账户桩:", err)
		}
	}
	seedCF := func(acct, ccy, kind string, amt float64) {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
			(account_id,venue,ccy,kind,amount,source_ref,source_table,occurred_at)
			VALUES($1,'okx',$2,$3,$4,1,'test',now())`, acct, ccy, kind, amt); err != nil {
			t.Fatal("cashflow桩:", err)
		}
	}
	seedCF("okx:trading", "USDT", "trade_pnl", 100)
	seedCF("okx:earn", "USDT", "deposit", 40)
	seedCF("okx:trading", "USDT", "interest", 30) // earn_accrual_gap resolver 现算源（venue级查询）
	seedRes := func(venue, ccy, acct, resolver string, amt float64) {
		res := any(nil)
		if resolver != "" {
			res = resolver
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_known_residual
			(venue,ccy,amount_usd,reason,ticket_ref,expires_at,state,resolver,account_id)
			VALUES($1,$2,$3,'test','O-1',now()+interval '1 day','active',$4,$5)`,
			venue, ccy, amt, res, acct); err != nil {
			t.Fatal("豁免桩:", err)
		}
	}
	seedRes("okx", "USDT", "okx:earn", "", 10)
	seedRes("okx", "USDT", "okx:trading", "", 5)
	seedRes("okx", "USDT", "okx:trading", "earn_accrual_gap", 10)
	seedRes("okx", "BTC", "okx:earn", "qty:0.0207", 1213.49)

	accts, err := ledger.AccountRows(ctx, pool, "active")
	if err != nil {
		t.Fatal(err)
	}
	wl := map[[2]string]bool{
		{"okx:trading", "USDT"}: true, {"okx:earn", "USDT"}: true, {"okx:earn", "BTC"}: true,
	}
	ven := map[[2]string]float64{
		{"okx:trading", "USDT"}: 110, {"okx:earn", "USDT"}: 35, {"okx:earn", "BTC"}: 0.5,
	}
	parked := map[[2]string]float64{{"okx", "USDT"}: 7} // venue级键——归earn户钉
	empty := map[[2]string]float64{}
	noMtm := func(string) float64 { return 0 }

	rs, err := assembleRows(ctx, pool, accts, ven, wl, parked, empty, empty, noMtm)
	if err != nil {
		t.Fatal("assembleRows:", err)
	}
	byKey := map[[2]string]acctReconRow{}
	for _, r := range rs {
		byKey[[2]string{r.acct, r.ccy}] = r
		// ①账户级键钉——裸 venue 键（旧病灶形）不得出现
		if r.acct == "okx" || r.acct == "mt5" {
			t.Fatalf("裸 venue 键行=旧病灶形复现: %+v", r)
		}
	}
	tr, ok := byKey[[2]string{"okx:trading", "USDT"}]
	if !ok {
		t.Fatal("okx:trading/USDT 行缺")
	}
	// ②白名单账户级键中（旧版 venue 级 wl[k] 永假）
	if !tr.inWL {
		t.Fatal("okx:trading/USDT inWL 应真——账户级键白名单钉")
	}
	if tr.cf != 130 { // trade_pnl100+interest30 同计入（kind NOT IN earn_in/out 口径）
		t.Fatalf("trading cf 应130 得%.2f", tr.cf)
	}
	if tr.comp != 0 {
		t.Fatalf("parked 不归 trading 户——comp 应0 得%.2f", tr.comp)
	}
	er := byKey[[2]string{"okx:earn", "USDT"}]
	// ③parked venue级键归 earn 户
	if er.comp != 7 {
		t.Fatalf("earn comp 应7(parked归户) 得%.2f", er.comp)
	}
	if er.net != 47 || er.eq != 35 {
		t.Fatalf("earn net/eq 应47/35 得%.2f/%.2f", er.net, er.eq)
	}
	if !er.inWL {
		t.Fatal("okx:earn/USDT inWL 应真")
	}
	if b := byKey[[2]string{"okx:earn", "BTC"}]; !b.inWL {
		t.Fatal("okx:earn/BTC inWL 应真")
	}

	// ④豁免账户精确——earn 户静态行不漏进 trading 户
	uexT, _, err := exemptOf(ctx, pool, "okx", "USDT", "okx:trading")
	if err != nil {
		t.Fatal(err)
	}
	// trading=static5+earn_accrual_gap现算30（interest累计,锚10带25未破）
	if uexT != 35 {
		t.Fatalf("trading 豁免应35(5+30) 得%.2f", uexT)
	}
	uexE, _, err := exemptOf(ctx, pool, "okx", "USDT", "okx:earn")
	if err != nil {
		t.Fatal(err)
	}
	if uexE != 10 {
		t.Fatalf("earn 豁免应10(账户精确不串户) 得%.2f", uexE)
	}
	// ⑤qty 币量豁免不进 USD 额
	uexB, qexB, err := exemptOf(ctx, pool, "okx", "BTC", "okx:earn")
	if err != nil {
		t.Fatal(err)
	}
	if uexB != 0 || qexB != 0.0207 {
		t.Fatalf("BTC 豁免应 usd0/qty0.0207 得%.2f/%.4f", uexB, qexB)
	}
	// 未归属账户=零豁免（fail-safe 不静默）
	if u, _, _ := exemptOf(ctx, pool, "okx", "USDT", "okx:funding"); u != 0 {
		t.Fatalf("funding 无豁免行应0 得%.2f", u)
	}
	_ = time.Now
}
