package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-52775 分桶夹具——七类行各一例落对桶+等值锚（行集未变的机械证）。
// 布景现钞行全集（venue<>'sim'∧六kind∧USDT/USD）：
//
//	①策略仓费(position_ref→dir_perp_mom)   →strategy
//	②演习仓费(position_ref→simdrill_*)     →drill
//	③clOrdId 命中 order_leg 的无仓账单费   →strategy（经 execution.strategy_ref）
//	④clOrdId=hdge* 账单费                  →hedge
//	⑤对冲 inst funding_settle(账单无 clOrdId)→hedge
//	⑥tag 命中 fin_bot_order 的账单费        →bot
//	⑦SPOT 账单费(含 raw={} 回填形)          →treasury
//	⑧无归因 SWAP 账单费                    →unattributed
//	⑨kind 集外行(interest/deposit)+⑩无配对 NULL 仓现货腿 →行集外（谓词未动锚）
func TestFinPnlBucketAttribution(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	exec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	// 策略+演习链
	var stratID, drillID int64
	for _, q := range []struct {
		tmpl string
		id   *int64
	}{
		{"dir_perp_mom", &stratID}, {"simdrill_probe", &drillID},
	} {
		if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
			VALUES('BTC-USDT-SWAP',$1,'live',100) RETURNING id`, q.tmpl).Scan(q.id); err != nil {
			t.Fatalf("strategy: %v", err)
		}
	}
	var execID, posID, dposID int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'BTC-USDT-SWAP',100,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatalf("exec: %v", err)
	}
	exec(`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state)
		VALUES($1,1,'dirleg1','okx','buy','BTC-USDT-SWAP',1,'filled')`, execID)
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
		VALUES($1,$2,'BTC-USDT-SWAP',100) RETURNING id`, execID, stratID).Scan(&posID); err != nil {
		t.Fatalf("pos: %v", err)
	}
	var dexecID int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'BTC-USDT-SWAP',50,'open') RETURNING id`, drillID).Scan(&dexecID); err != nil {
		t.Fatalf("dexec: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
		VALUES($1,$2,'BTC-USDT-SWAP',50) RETURNING id`, dexecID, drillID).Scan(&dposID); err != nil {
		t.Fatalf("dpos: %v", err)
	}
	// bot 单（tag=ofund inst=ETH-USDT-SWAP）
	exec(`INSERT INTO fin_bot_order(inst_id,algo_id,params,state,launched_at)
		VALUES('ETH-USDT-SWAP','algo1','{"tag":"ofund"}','launched',now()-interval '1 day')`)
	// 账单+现金行（现金行 source_ref 指账单 id 经 source_table='fin_venue_bill'）
	bill := func(billID, inst, itype string, raw string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_venue_bill(bill_id,ts,inst_id,inst_type,ccy,type,bal_chg,fee,raw)
			VALUES($1,now(),$2,$3,'USDT','fee',0,-1,$4::jsonb) RETURNING id`,
			billID, inst, itype, raw).Scan(&id); err != nil {
			t.Fatalf("bill %s: %v", billID, err)
		}
		return id
	}
	cash := func(kind string, amt float64, posRef interface{}, stbl string, sref int64) {
		t.Helper()
		exec(`INSERT INTO fin_cashflow(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at)
			VALUES($1,'okx','USDT',$2,$3,$4,$5,now())`, kind, amt, posRef, sref, stbl)
	}
	cash("fee", -1.00, posID, "fin_position", posID)   // ①策略仓费
	cash("fee", -0.50, dposID, "fin_position", dposID) // ②演习仓费
	cash("fee", -0.10, nil, "fin_venue_bill",
		bill("b_clo", "BTC-USDT-SWAP", "SWAP", `{"clOrdId":"dirleg1"}`)) // ③clOrdId 回指
	cash("fee", -1.71, nil, "fin_venue_bill",
		bill("b_hdg", "BTC-USDT-SWAP", "SWAP", `{"clOrdId":"hdge999"}`)) // ④hdge 腿
	cash("funding_settle", 0.07, nil, "fin_venue_bill",
		bill("b_hf", "BTC-USDT-SWAP", "SWAP", `{}`)) // ⑤对冲 funding（inst 判）
	cash("fee", -0.16, nil, "fin_venue_bill",
		bill("b_bot", "ETH-USDT-SWAP", "SWAP", `{"tag":"ofund"}`)) // ⑥bot tag
	cash("fee", -10.25, nil, "fin_venue_bill",
		bill("b_spot", "TRX-USDT", "SPOT", `{}`)) // ⑦SPOT 账外转换费
	cash("fee", -0.04, nil, "fin_venue_bill",
		bill("b_unk", "X-USDT-SWAP", "SWAP", `{}`)) // ⑧无归因 SWAP 费
	// ⑨⑩行集外锚：kind 集外行（interest/deposit）+无配对 NULL 仓现货腿
	exec(`INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
		VALUES('interest','okx','USDT',3,1,'fin_venue_bill',now()),
		      ('deposit','okx','USDT',500,1,'fin_venue_bill',now()),
		      ('spot_sell','okx','USDT',77,1,'fin_venue_bill',now())`)
	// 断言桶
	got := map[string]float64{}
	rows, err := pool.Query(ctx, `SELECT bucket,sum(amount) FROM fin_pnl_bucket GROUP BY 1`)
	if err != nil {
		t.Fatalf("bucket query: %v", err)
	}
	for rows.Next() {
		var b string
		var s float64
		if rows.Scan(&b, &s) == nil {
			got[b] = s
		}
	}
	rows.Close()
	want := map[string]float64{
		"strategy": -1.10, "drill": -0.50, "hedge": -1.64,
		"bot": -0.16, "treasury": -10.25, "unattributed": -0.04,
	}
	for b, w := range want {
		if d := got[b] - w; d > 1e-9 || d < -1e-9 {
			t.Fatalf("bucket %s: got %.4f want %.4f（全表=%v）", b, got[b], w, got)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("桶集异: got=%v", got)
	}
	// 等值锚①：Σ 全桶==行集原样求和（行集判别式未动的机械证）
	var all, oldDef float64
	if err := pool.QueryRow(ctx, `SELECT coalesce(sum(amount),0) FROM fin_pnl_bucket`).Scan(&all); err != nil {
		t.Fatalf("all: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT coalesce(sum(amount),0) FROM fin_cashflow f
		WHERE venue<>'sim' AND kind IN ('fee','funding_settle','trade_pnl','rollback_cost','spot_buy','spot_sell')
		  AND ccy IN ('USDT','USD')
		  AND NOT (
		    kind IN ('spot_buy','spot_sell') AND position_ref IS NULL
		    AND NOT EXISTS (
		      SELECT 1 FROM fin_cashflow m
		      JOIN fin_order_leg ol ON m.source_table='fin_order_leg' AND ol.id=m.source_ref
		      JOIN fin_risk_decision d ON f.source_table='fin_risk_decision' AND d.id=f.source_ref
		      WHERE m.position_ref IS NOT NULL AND m.kind IN ('spot_buy','spot_sell')
		        AND m.venue=f.venue AND m.ccy=f.ccy AND sign(m.amount)=-sign(f.amount)
		        AND m.occurred_at BETWEEN f.occurred_at-interval '120 seconds'
		                            AND f.occurred_at+interval '120 seconds'
		        AND split_part(ol.inst_id,'-',1)=d.intent->>'ccy'))`).Scan(&oldDef); err != nil {
		t.Fatalf("oldDef: %v", err)
	}
	if d := all - oldDef; d > 1e-9 || d < -1e-9 {
		t.Fatalf("等值锚① 全桶%.4f≠行集%.4f", all, oldDef)
	}
	// 等值锚②：Σ fin_pnl_net==策略桶
	var net float64
	if err := pool.QueryRow(ctx, `SELECT coalesce(sum(amount),0) FROM fin_pnl_net`).Scan(&net); err != nil {
		t.Fatalf("net: %v", err)
	}
	if d := net - want["strategy"]; d > 1e-9 || d < -1e-9 {
		t.Fatalf("等值锚② fin_pnl_net=%.4f≠策略桶%.4f", net, want["strategy"])
	}
	// fin_pnl_net 列序不变锚（六列无 bucket）
	var ncol int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema=current_schema() AND table_name='fin_pnl_net'`).Scan(&ncol); err != nil || ncol != 6 {
		t.Fatalf("fin_pnl_net 列数=%d err=%v（列序变=消费面静默换口径）", ncol, err)
	}
}

// O-52775 对冲费不进未释——books 盈亏桶读全桶后,hdge 账单费计盈亏桶
// （ΔNAV=-2 全部释于盈亏,未释残差≈0 不升件）。
func TestBooksHedgeFeeNotResidual(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ops_event
		WHERE esc_scope='nav_residual' OR ticket='books_daily'`); err != nil {
		t.Fatalf("clean: %v", err)
	}
	nav := func(hoursAgo float64, equity float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve(ts,venue,ccy,equity,src)
			VALUES(now()-make_interval(hours=>$1),'okx','NAV',$2,'test')`, hoursAgo, equity); err != nil {
			t.Fatalf("nav: %v", err)
		}
	}
	nav(26, 10000)
	// 窗内对冲费 -2（hdge 腿）——NAV 同额下落,残差应≈0
	var billID int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_venue_bill(bill_id,ts,inst_id,inst_type,ccy,type,bal_chg,fee,raw)
		VALUES('bh1',now()-interval '12 hours','BTC-USDT-SWAP','SWAP','USDT','fee',0,-2,
		'{"clOrdId":"hdge123"}'::jsonb) RETURNING id`).Scan(&billID); err != nil {
		t.Fatalf("bill: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
		VALUES('fee','okx','USDT',-2,$1,'fin_venue_bill',now()-interval '12 hours')`, billID); err != nil {
		t.Fatalf("cash: %v", err)
	}
	nav(0, 9998)
	svc := coreService{pool: pool}
	svc.booksBeat(ctx, map[string]time.Time{})
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='books_daily' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("note: %v", err)
	}
	if !strings.Contains(note, "盈亏-2.00") {
		t.Fatalf("对冲费未入盈亏桶: %s", note)
	}
	var esc int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='nav_residual'`).Scan(&esc); err != nil || esc != 0 {
		t.Fatalf("对冲费不应酿未释升件: esc=%d err=%v note=%s", esc, err, note)
	}
}
