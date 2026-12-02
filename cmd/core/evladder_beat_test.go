package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-54608 阶梯 shadow 全链冒烟：三源枚举（strat/bot/earn）→四维读数→
// 判级→滞回→量表落账；同纹二拍抑报+hist 解析回环。
// 夹具刻意薄证据——断言结构与机读字段而非具体级别（级别判据归
// evladder 包单测）。
func TestEvladderBeatSmoke(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event WHERE ticket='evidence_ladder'`,
		`DELETE FROM md_klines`,
		`DELETE FROM fin_strategy`, `DELETE FROM fin_strategy_transition`,
		`DELETE FROM fin_paper_fill`, `DELETE FROM fin_position`,
		`DELETE FROM fin_execution`, `DELETE FROM fin_cashflow`,
		`DELETE FROM fin_bot_order`, `DELETE FROM fin_bot_equity_snap`,
		`DELETE FROM fin_holding`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	day0 := time.Now().UTC().Truncate(24 * time.Hour)

	// ── regime 日序列：6 品种 ×45 日，前 22 日上行后 22 日下行→
	// 窗内应覆盖 up+down（sideways 由横盘段或中位带内日补）。
	for s := 0; s < 6; s++ {
		inst := "EVL" + string(rune('A'+s)) + "-USDT-SWAP"
		for i := 44; i >= 0; i-- {
			drift := 0.012
			if i < 22 {
				drift = -0.012 // 早段跌→窗内 down；近段涨→up
			}
			c := 100 * expApprox(drift*float64(44-i))
			ts := day0.AddDate(0, 0, -i)
			if _, err := pool.Exec(ctx, `INSERT INTO md_klines
				(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
				VALUES('okx',$1,'1D',$2,$3,$3,$3,$3,1,1,true)`,
				inst, ts, c); err != nil {
				t.Fatal(err)
			}
		}
	}

	// ── strat 族：dir_perp_mom 纸面 20 日 fill（薄证据→L0/L1 域）。
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,
		notional_usd,direction,venue,created_at) VALUES('EVL1-USDT','dir_perp_mom','paper',
		100,'long_perp','okx',$1) RETURNING id`, day0.AddDate(0, 0, -30)).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd,ts)
			VALUES($1,'pnl','EVL1-USDT',2.5,$2)`, sid, day0.AddDate(0, 0, -i)); err != nil {
			t.Fatal(err)
		}
	}

	// ── bot 族：1 launched + 逐日末快照 15 日（total_pnl 走平缓升→日收益为正）。
	var bid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_bot_order(strategy_id,venue,inst_id,algo_id,algo_ord_type,params,state,launched_at)
		VALUES(NULL,'okx','BTC-USDT','EVLALGO','grid','{}','launched',$1) RETURNING id`,
		day0.AddDate(0, 0, -15)).Scan(&bid); err != nil {
		t.Fatal(err)
	}
	for i := 14; i >= 0; i-- {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_equity_snap(bot_id,algo_id,inst_id,ts,investment,total_pnl,details)
			VALUES($1,'EVLALGO','BTC-USDT',$2,100,$3,'{}')`, bid, day0.AddDate(0, 0, -i), float64(14-i)*0.05); err != nil {
			t.Fatal(err)
		}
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
	svc.evladderBeat(ctx)

	var note string
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='evidence_ladder'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("量表行数=%d err=%v 期 1", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='evidence_ladder' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	t.Logf("阶梯量表样例: %s", note)
	for _, seg := range []string{
		"v=", "fam=strat:dir_perp_mom", "fam=bot:okx:BTC-USDT", "fam=earn:okx:savings",
		"lvl=", "act=", "rsug=", "sug=", "reg=", "surv=", "frac=", "net=",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("note 缺段 %q:\n%s", seg, note)
		}
	}
	// 机读解析回环：三族段全可解析且 k=v 齐。
	segs := evlParseSegs(note)
	for _, fam := range []string{"strat:dir_perp_mom", "bot:okx:BTC-USDT", "earn:okx:savings"} {
		kv, ok := segs[fam]
		if !ok {
			t.Fatalf("解析缺族 %s: %v", fam, segs)
		}
		for _, k := range []string{"lvl", "act", "rsug", "sug", "n", "wl", "t", "reg", "surv", "frac", "net"} {
			if _, ok := kv[k]; !ok {
				t.Fatalf("族 %s 缺字段 %s: %v", fam, k, kv)
			}
		}
	}
	// 同纹二拍抑报（指纹闸）。
	svc.evladderBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='evidence_ladder'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("二拍重报 n=%d err=%v", n, err)
	}
}

// expApprox 测试用 e^x 近似（避免 math.Exp 逐点漂移断言面——单调足够）。
func expApprox(x float64) float64 {
	// Taylor 8 阶——测试夹具精度足够。
	s := 1.0
	term := 1.0
	for i := 1; i <= 8; i++ {
		term *= x / float64(i)
		s += term
	}
	return s
}
