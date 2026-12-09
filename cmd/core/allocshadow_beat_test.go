package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestAllocShadowBeatSmoke O-60750 D2 全链冒烟——帧消费
// （alloc_inputs+evidence_ladder 契约段）→五级链应配→实配台账
// 三源对拍→量表帧落账+同纹二拍抑报。
//
// 夹具账（nav=10000，权重 .02/.06/.15/.25，risk帽.05，簇帽.4，
// venue帽.6 全缺省）：
//
//	strat:ash_strat  lvl=3 act=400  base=1500→risk截250  d=-150
//	bot:okx:BTC-USDT lvl=2 act=250  base=600→cap截500    d=+250
//	earn:okx:savings lvl=1 act=1000 base=200 无压        d=-800
//
// 榜序 |d|：earn(800)>bot(250)>strat(150)；over=2 under=1。
func TestAllocShadowBeatSmoke(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event`,
		`DELETE FROM fin_strategy`, `DELETE FROM fin_strategy_transition`,
		`DELETE FROM fin_bot_equity_snap`, `DELETE FROM fin_bot_order`,
		`DELETE FROM fin_holding`, `DELETE FROM md_equity_curve`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	day0 := time.Now().UTC()

	// ── 枚举三源（evlSubjects 同径口径）：strat live 400 名义
	// /bot launched 250 末快照/earn USDT 1000。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy
		(inst_id,template_ref,state,notional_usd,direction,venue,created_at)
		VALUES('ASH1-USDT','ash_strat','live',400,'long_perp','okx',$1)`,
		day0.AddDate(0, 0, -30)); err != nil {
		t.Fatal(err)
	}
	var bid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_bot_order
		(strategy_id,venue,inst_id,algo_id,algo_ord_type,params,state,launched_at)
		VALUES(NULL,'okx','BTC-USDT','ASHALGO','grid','{"minPx":55000,"maxPx":75000}',
		'launched',$1) RETURNING id`, day0.AddDate(0, 0, -15)).Scan(&bid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_equity_snap
		(bot_id,algo_id,inst_id,ts,investment,total_pnl,details)
		VALUES($1,'ASHALGO','BTC-USDT',$2,250,1,'{}')`, bid, day0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_holding
		(venue,kind,ccy,product,amount,asof_ts)
		VALUES('okx','earn_flexible','USDT','savings',1000,$1)`, day0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve
		(ts,venue,ccy,equity,src) VALUES($1,'ledger','USDT',10000,'report_daily')`,
		day0); err != nil {
		t.Fatal(err)
	}

	// ── 输入帧——契约段形与 ainSeg/evlSeg 逐字同源（D1/C1 已发帧
	// 契约即接口，禁重读证据源）。
	ainNote := "v=f1 nav=10000 " +
		"fam=strat:ash_strat act=3 net=0.01:ret_day:20:400:q=ok " +
		"risk=100:50:table:q=ok cap=2000:vol:5000:q=ok " +
		"corr=:nan:0:0:q=unknown liq=1:5:const_exit:q=ok " +
		"cost=10:12:2:usd:30:q=ok | " +
		"fam=bot:okx:BTC-USDT act=3 net=0.001:ret_day:10:250:q=ok " +
		"risk=0:0:na:q=unknown cap=500:vol:2000:q=ok " +
		"corr=coin_BTC:0.8:3:2:q=ok liq=0.5:20:grid:q=ok " +
		"cost=2:3:1:usd:30:q=ok | " +
		"fam=earn:okx:savings act=3 net=0.2:usd_day:15:1:q=ok " +
		"risk=0:0:na:q=unknown cap=nan:na:nan:q=unknown " +
		"corr=:nan:0:0:q=unknown liq=0:0:const_exit:q=ok " +
		"cost=3:3:0:usd:30:q=ok"
	evlNote := "v=f2 " +
		"fam=strat:ash_strat lvl=3 act=live_small rsug=live_scaled sug=live_small " +
		"n=8/4 w=6 wl=0.35 t=1.9 mr=0.8 nn=15 reg=2/3 ad=20 surv=90 dead=0 " +
		"frac=0.67 net=0.01 pd=20 pnet=80 | " +
		"fam=bot:okx:BTC-USDT lvl=2 act=live_small rsug=live_small sug=live_small " +
		"n=5/2 w=4 wl=0.3 t=1.5 mr=0.4 nn=15 reg=1/3 ad=10 surv=15 dead=0 " +
		"frac=0.33 net=0.001 pd=10 pnet=5 | " +
		"fam=earn:okx:savings lvl=1 act=live_small rsug=paper sug=paper " +
		"n=9/3 w=5 wl=0.2 t=0.9 mr=0.1 nn=15 reg=2/3 ad=15 surv=43 dead=0 " +
		"frac=0.5 net=0.2 pd=15 pnet=3"
	for _, in := range []struct{ ticket, note string }{
		{"alloc_inputs", ainNote},
		{"evidence_ladder", evlNote},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event
			(seat,event,ticket,note,ts) VALUES('探测席','量表',$1,$2,$3)`,
			in.ticket, in.note, day0); err != nil {
			t.Fatal(err)
		}
	}

	svc := coreService{pool: pool}
	svc.allocShadowBeat(ctx)

	var note string
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='alloc_shadow'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("量表行数=%d err=%v 期 1", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='alloc_shadow' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	t.Logf("shadow 分配帧样例: %s", note)
	// 头注 Σ 账——sh=250+500+200=950、act=400+250+1000=1650、
	// d=-700、over=2 under=1。
	for _, seg := range []string{
		"v=", "nav=10000", "sh=950", "act=1650", "d=-700",
		"over=2", "under=1",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("头注缺段 %q:\n%s", seg, note)
		}
	}
	// 榜序钉死——earn(800)首段>bot(250)>strat(150)序断言。
	iE := strings.Index(note, "fam=earn:okx:savings")
	iB := strings.Index(note, "fam=bot:okx:BTC-USDT")
	iS := strings.Index(note, "fam=strat:ash_strat")
	if !(iE > 0 && iB > iE && iS > iB) {
		t.Fatalf("榜序不符 |d| 降序:\n%s", note)
	}
	// 逐族段钉死——五级链读数+bnd 标记+差分榜。
	for _, seg := range []string{
		"fam=earn:okx:savings lvl=1 tr=live_small sh=200 act=1000 d=-800",
		"fam=bot:okx:BTC-USDT lvl=2 tr=live_small sh=500 act=250 d=250 bnd=cap ven=okx clu=coin_BTC",
		"fam=strat:ash_strat lvl=3 tr=live_small sh=250 act=400 d=-150 bnd=risk",
		"ven=okx", ",over", ",under",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("族段缺读数 %q:\n%s", seg, note)
		}
	}
	// 全输入齐——无 insuff 尾段。
	if strings.Contains(note, "insuff=") {
		t.Fatalf("齐输入伪报 insuff:\n%s", note)
	}
	// 同纹二拍抑报（gaugeDue 指纹闸）。
	svc.allocShadowBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='alloc_shadow'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("二拍重报 n=%d err=%v", n, err)
	}
}

// TestAllocShadowBeatInsuff 降级词表——输入帧双缺+NAV 缺→insuff
// 如实标仍照落（机械落帧纪律——全缺亦出帧不缺席）。
func TestAllocShadowBeatInsuff(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event`,
		`DELETE FROM fin_strategy`, `DELETE FROM fin_strategy_transition`,
		`DELETE FROM fin_bot_equity_snap`, `DELETE FROM fin_bot_order`,
		`DELETE FROM fin_holding`, `DELETE FROM md_equity_curve`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// 仅枚举行（无帧无 NAV）——lvl 缺段→lvl_miss+sh=0 如实零应配。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_holding
		(venue,kind,ccy,product,amount,asof_ts)
		VALUES('okx','earn_flexible','USDT','savings',500,now())`); err != nil {
		t.Fatal(err)
	}
	svc := coreService{pool: pool}
	svc.allocShadowBeat(ctx)
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='alloc_shadow' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("insuff 帧未落（机械落帧纪律违）: %v", err)
	}
	t.Logf("insuff 帧样例: %s", note)
	for _, seg := range []string{
		"insuff=", "card_frame", "evl_frame", "nav",
		"lvl_miss", "card_miss", "fam=earn:okx:savings", "sh=0",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("insuff 帧缺词 %q:\n%s", seg, note)
		}
	}
}
