package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-54610 组合风险帽 shadow 全链冒烟：五源敞口装配（position/bot/
// holding/cmc/trx）→四维 Assess→量表落账；同纹二拍抑报。
// 夹具断言结构与机读字段——判据口径归 riskcap 包单测。
func TestRiskcapBeatSmoke(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event WHERE ticket='portfolio_riskcap'`,
		`DELETE FROM md_equity_curve`, `DELETE FROM md_klines`,
		`DELETE FROM fin_position`, `DELETE FROM fin_execution`,
		`DELETE FROM fin_strategy`, `DELETE FROM fin_strategy_transition`,
		`DELETE FROM fin_bot_equity_snap`, `DELETE FROM fin_bot_order`,
		`DELETE FROM fin_holding`,
		`DELETE FROM fin_cmc_positions`, `DELETE FROM fin_cmc_account_summary`,
		`DELETE FROM fin_trx_account`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	day0 := time.Now().UTC().Truncate(24 * time.Hour)

	// ── NAV+okx 簿日权益：NAV 最新帧 + okx|USDT 逐日末（corr 组件）。
	if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve(ts,venue,ccy,equity,src)
		VALUES($1,'ledger','USDT',120000,'report_daily')`, day0); err != nil {
		t.Fatal(err)
	}
	for i := 14; i >= 0; i-- {
		if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve(ts,venue,ccy,equity,src)
			VALUES($1,'okx','USDT',$2,'test')`, day0.AddDate(0, 0, -i), 50000+float64(i)); err != nil {
			t.Fatal(err)
		}
	}
	// ── TRX 价：14 日 1D 棒（corr 组件原料）。
	for i := 14; i >= 0; i-- {
		if _, err := pool.Exec(ctx, `INSERT INTO md_klines
			(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
			VALUES('okx','TRX-USDT','1D',$1,0.29,0.29,0.29,0.29,1,1,true)`,
			day0.AddDate(0, 0, -i)); err != nil {
			t.Fatal(err)
		}
	}

	// ── position 源：okx long_perp BTC 50k + mt5 short_perp BTC 30k
	// （跨 venue 净额合并=20k 净多）。
	var sid1, sid2 int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,
		notional_usd,direction,venue,created_at) VALUES('BTC-USDT-SWAP','dir_perp_mom','live',
		50000,'long_perp','okx',$1) RETURNING id`, day0.AddDate(0, 0, -20)).Scan(&sid1); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,
		notional_usd,direction,venue,created_at) VALUES('BTCUSD','mt5_dir_mom','live',
		30000,'short_perp','mt5',$1) RETURNING id`, day0.AddDate(0, 0, -20)).Scan(&sid2); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		sid  int64
		inst string
		usd  float64
	}{{sid1, "BTC-USDT-SWAP", 50000}, {sid2, "BTCUSD", 30000}} {
		var eid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution
			(strategy_ref,inst_id,notional_usd,state) VALUES($1,$2,$3,'legged')
			RETURNING id`, x.sid, x.inst, x.usd).Scan(&eid); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_position
			(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
			VALUES($1,$2,$3,$4,$5)`, eid, x.sid, x.inst, x.usd, day0.AddDate(0, 0, -5)); err != nil {
			t.Fatal(err)
		}
	}

	// ── bot 源：launched BTC-USDT 网格 + 14 日快照（corr 组件）。
	var bid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_bot_order(strategy_id,venue,inst_id,algo_id,algo_ord_type,params,state,launched_at)
		VALUES(NULL,'okx','BTC-USDT','RCPALGO','grid','{}','launched',$1) RETURNING id`,
		day0.AddDate(0, 0, -15)).Scan(&bid); err != nil {
		t.Fatal(err)
	}
	for i := 14; i >= 0; i-- {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_equity_snap(bot_id,algo_id,inst_id,ts,investment,total_pnl,details)
			VALUES($1,'RCPALGO','BTC-USDT',$2,10000,$3,'{}')`,
			bid, day0.AddDate(0, 0, -i).Add(12*time.Hour), float64(14-i)*0.1); err != nil {
			t.Fatal(err)
		}
	}

	// ── holding 源：okx earn_flexible USDT 5000（stable 簇）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_holding(venue,kind,ccy,product,amount,asof_ts)
		VALUES('okx','earn_flexible','USDT','savings',5000,$1)`, day0); err != nil {
		t.Fatal(err)
	}

	// ── cmc 源：1 账户 summary+2 持仓（XAUUSD buy/sell 对）。
	// 最新批 fetched_at=now()（stale 阈内）；史行供 corr 日序列。
	fetched := day0.Add(6 * time.Hour)
	now := time.Now().UTC()
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_account_summary(account_id,total_account_value,
		total_cash_balance,total_unrealised_pnl,total_equity_free_for_margin,total_equity_used_in_margin,fetched_at)
		VALUES(1,80000,60000,2000,50000,30000,$1)`, fetched); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		ts := day0.AddDate(0, 0, -i).Add(6 * time.Hour)
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_account_summary(account_id,total_account_value,
			total_equity_used_in_margin,fetched_at) VALUES(1,$1,$2,$3)`,
			80000-float64(i)*10, 30000-float64(i), ts); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []struct {
		inst, dir string
		qty       float64
	}{
		{"XAUUSD", "Buy", 2}, {"XAGUSD", "Sell", 100},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_positions(account_id,instrument_id,direction,
			quantity,entry_price,evaluation_bid_price,evaluation_ask_price,opened_at,fetched_at)
			VALUES(1,$1,$2,$3,100,99,101,$4,$5)`,
			p.inst, p.dir, p.qty, day0.AddDate(0, 0, -3), fetched); err != nil {
			t.Fatal(err)
		}
	}

	// ── trx 源：质押账户快照（balance+tron_power）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_trx_account(address,votes_total,balance_sun,
		allowance_sun,energy_delegated,bandwidth_staked,net_limit,tron_power,fetched_at)
		VALUES('TTest',1000,500000000,0,0,0,0,145843000000,$1)`, day0); err != nil {
		t.Fatal(err)
	}

	// 最新批对齐 now()——stale 阈内读数（cmc_stale_minutes/trx_stale_hours）。
	for _, q := range []string{
		`UPDATE fin_cmc_account_summary SET fetched_at=$1 WHERE account_id=1
			AND fetched_at=(SELECT max(fetched_at) FROM fin_cmc_account_summary)`,
		`UPDATE fin_cmc_positions SET fetched_at=$1`,
		`UPDATE fin_trx_account SET fetched_at=$1`,
	} {
		if _, err := pool.Exec(ctx, q, now); err != nil {
			t.Fatal(err)
		}
	}

	svc := coreService{pool: pool}
	svc.riskcapBeat(ctx)

	var note string
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='portfolio_riskcap'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("量表行数=%d err=%v 期 1", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='portfolio_riskcap' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	t.Logf("风险帽量表样例: %s", note)
	for _, seg := range []string{
		"v=", "nav=120000", "ven=okx", "ven=mt5", "ven=tron", "ven=cmc",
		"cny=BTC[btc]", "cny=TRX", "cny=USDT[stable]", "mgn ", "cor ",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("note 缺段 %q:\n%s", seg, note)
		}
	}
	// BTC 净额跨 venue 合并=50000-30000=20000（机读字段实证）。
	if !strings.Contains(note, "net=20000") {
		t.Fatalf("BTC 跨 venue 净额应=20000:\n%s", note)
	}
	// TRX 锁仓原料在文面（lck>0）。
	if !strings.Contains(note, "lck=") || strings.Contains(note, "cny=TRX[coin_TRX] net=0 lck=0") {
		t.Fatalf("TRX 锁仓读数缺失:\n%s", note)
	}
	// 同纹二拍抑报（指纹闸）。
	svc.riskcapBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='portfolio_riskcap'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("二拍重报 n=%d err=%v", n, err)
	}
}
