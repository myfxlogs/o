package main

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/portfolio/evladder"
	"o/internal/store/pgstore"
)

// TestAinNetFieldsDenom O-60470 净收益五元组逐 unit 对拍
// （canonical 分母口径表）：strat ClosedN>0→R 分母 NaN（装配器
// 从 ainRisk 取 1R）；纸面回退/bot→ret_day 分母=RetDenomUSD
// 样本日在册资本聚类均值；earn→usd_day 恒等分母 1；
// 零样本→missing+NaN。
func TestAinNetFieldsDenom(t *testing.T) {
	ev := evladder.Input{}
	ev.Stat.ClosedN, ev.Stat.MeanR = 5, 1.2
	m, u, n, d, st := ainNetFields(evlSubj{key: "strat:x"}, ev)
	if u != "R" || n != 5 || !math.IsNaN(d) || st != "" || m != 1.2 {
		t.Fatalf("strat R → %v:%s:%d:%v:%s want 1.2:R:5:nan:", m, u, n, d, st)
	}
	// strat 纸面回退 ret_day——分母=在册名义聚类均值
	ev = evladder.Input{}
	ev.Stat.PaperDays, ev.Stat.RetDenomUSD = 20, 500
	ev.Cost.NetExpect = 0.01
	m, u, n, d, st = ainNetFields(evlSubj{key: "strat:x"}, ev)
	if u != "ret_day" || n != 20 || d != 500 || st != "" || m != 0.01 {
		t.Fatalf("strat ret_day → %v:%s:%d:%v:%s want .01:ret_day:20:500:", m, u, n, d, st)
	}
	// bot ret_day——分母=在册投资聚类均值同源直引
	ev = evladder.Input{}
	ev.Stat.ClosedN, ev.Stat.MeanR, ev.Stat.RetDenomUSD = 13, 0.0012, 88
	m, u, n, d, st = ainNetFields(evlSubj{key: "bot:okx:X"}, ev)
	if u != "ret_day" || n != 13 || d != 88 || st != "" || m != 0.0012 {
		t.Fatalf("bot ret_day → %v:%s:%d:%v:%s want .0012:ret_day:13:88:", m, u, n, d, st)
	}
	// earn usd_day——恒等分母 1
	ev = evladder.Input{}
	ev.Stat.ClosedN, ev.Stat.MeanR = 9, 0.4
	m, u, n, d, st = ainNetFields(evlSubj{key: "earn:okx:savings"}, ev)
	if u != "usd_day" || n != 9 || d != 1 || st != "" || m != 0.4 {
		t.Fatalf("earn usd_day → %v:%s:%d:%v:%s want .4:usd_day:9:1:", m, u, n, d, st)
	}
	// 零样本→missing+NaN
	m, u, n, d, st = ainNetFields(evlSubj{key: "bot:okx:Y"}, evladder.Input{})
	if u != "" || n != 0 || !math.IsNaN(d) || st != "missing" {
		t.Fatalf("missing → %v:%s:%d:%v:%s want ::0:nan:missing", m, u, n, d, st)
	}
}

// O-54616 引擎输入卡 shadow 全链冒烟：evlSubjects 同口径枚举
// （strat/bot/earn）→六维装配→allocin.Assemble→量表落账；
// 同纹二拍抑报。夹具刻意薄证据——断言结构/quality 四态/钉死
// 口径（earn cap=unknown、liq const_exit 0/0）而非具体读数。
func TestAllocinBeatSmoke(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t) // 独立 schema——共享面夹具不互踩（famedge 先例）
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event WHERE ticket='alloc_inputs'`,
		`DELETE FROM md_klines`, `DELETE FROM md_tick_scan`,
		`DELETE FROM fin_strategy`, `DELETE FROM fin_strategy_transition`,
		`DELETE FROM fin_paper_fill`, `DELETE FROM fin_position`,
		`DELETE FROM fin_cashflow`,
		`DELETE FROM fin_bot_equity_snap`, `DELETE FROM fin_bot_order`,
		`DELETE FROM fin_holding`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	day0 := time.Now().UTC().Truncate(24 * time.Hour)

	// ── strat 族（paper-only→cap=paper_exempt unknown）：20 日 fill。
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,
		notional_usd,direction,venue,created_at) VALUES('AIN1-USDT','ain_strat','paper',
		100,'long_perp','okx',$1) RETURNING id`, day0.AddDate(0, 0, -30)).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd,ts)
			VALUES($1,'pnl','AIN1-USDT',2.5,$2)`, sid, day0.AddDate(0, 0, -i)); err != nil {
			t.Fatal(err)
		}
	}

	// ── bot 族：launched+params(minPx/maxPx)+15 日快照+8 日 K 线
	// （vol24h/σ_d 原料）+tick_scan 现价。
	var bid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_bot_order(strategy_id,venue,inst_id,algo_id,algo_ord_type,params,state,launched_at)
		VALUES(NULL,'okx','BTC-USDT','AINALGO','grid','{"minPx":55000,"maxPx":75000}','launched',$1) RETURNING id`,
		day0.AddDate(0, 0, -15)).Scan(&bid); err != nil {
		t.Fatal(err)
	}
	for i := 14; i >= 0; i-- {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_equity_snap(bot_id,algo_id,inst_id,ts,investment,total_pnl,details)
			VALUES($1,'AINALGO','BTC-USDT',$2,100,$3,'{}')`, bid, day0.AddDate(0, 0, -i), float64(14-i)*0.05); err != nil {
			t.Fatal(err)
		}
	}
	for i := 7; i >= 0; i-- {
		c := 60000 + float64(i%3)*500 // 交替收盘→σ_d>0
		if _, err := pool.Exec(ctx, `INSERT INTO md_klines
			(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
			VALUES('okx','BTC-USDT','1D',$1,$2,$2,$2,$2,10,50000,true)`,
			day0.AddDate(0, 0, -i), c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_tick_scan(ts,venue,inst_id,last,bid,ask,recv_ts)
		VALUES($1,'okx','BTC-USDT',60000,59990,60010,$1)`, day0); err != nil {
		t.Fatal(err)
	}

	// ── earn 族：holding + 15 日 interest。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_holding(venue,kind,ccy,product,amount,asof_ts)
		VALUES('okx','earn_flexible','USDT','savings',1000,$1)`, day0); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 15; i++ {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,occurred_at,account_id,source_table,source_ref)
			VALUES('interest','okx','USDT',0.2,$1,'okx:earn','fin_cashflow',$2)`,
			day0.AddDate(0, 0, -i), i+1); err != nil {
			t.Fatal(err)
		}
	}

	svc := coreService{pool: pool}
	svc.allocinBeat(ctx)

	var note string
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='alloc_inputs'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("量表行数=%d err=%v 期 1", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='alloc_inputs' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	t.Logf("输入卡量表样例: %s", note)
	for _, seg := range []string{
		"v=", "nav=", "fam=strat:ain_strat", "fam=bot:okx:BTC-USDT",
		"fam=earn:okx:savings",
		"net=", "risk=", "cap=", "corr=", "liq=", "cost=", "q=",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("note 缺段 %q:\n%s", seg, note)
		}
	}
	// O-60470 分母实值锚（canonical 分母口径表逐 unit 对拍）——
	// strat 纸面 ret_day denom=在册名义 100（30 样本日Σ均值）；
	// bot ret_day denom=在册投资 100（14 样本日Σ均值）；
	// earn usd_day denom=1 恒等。禁 denom=0 伪真值出件。
	for _, seg := range []string{
		"net=0.01667:ret_day:30:100:q=ok",
		"net=0.0005:ret_day:14:100:q=ok",
		"net=0.2:usd_day:15:1:q=ok",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("net 段缺实值分母 %q:\n%s", seg, note)
		}
	}
	if strings.Contains(note, ":0:q=ok") {
		t.Fatalf("denom=0 伪真值出件（O-60470 禁线）:\n%s", note)
	}
	// 钉死口径断言：earn 三维 unknown（risk/cap/corr 族类无估算器）+
	// earn liq=const_exit 0/0；paper strat cap=paper_exempt。
	if c := strings.Count(note, "q=unknown"); c < 3 {
		t.Fatalf("unknown quality 计数=%d 期>=3:\n%s", c, note)
	}
	if !strings.Contains(note, "paper_exempt") {
		t.Fatalf("paper 族 cap 缺 paper_exempt 标:\n%s", note)
	}
	if !strings.Contains(note, "liq=0:0:const_exit:q=ok") &&
		!strings.Contains(note, "liq=0:0:const_exit:q=") {
		t.Fatalf("earn liq 缺 const_exit 0/0:\n%s", note)
	}
	// 同纹二拍抑报（指纹闸）。
	svc.allocinBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='alloc_inputs'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("二拍重报 n=%d err=%v", n, err)
	}
}
