package hunger

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// O-70780 复盘器桩测：判词全谱（ok/wrong_tp/wrong_sl_overband/forced_loss/
// hedge_unpaired/no_close_reason/no_pnl/drill）+判错→pending 教训全链+
// 复盘行留账+同签名去重不产+窗口外仓不入扫。

// replaySeed 仓三件套落库（exec→strategy→position→可选 pnl/guard）。
// 返回 position_id。
func replaySeed(t *testing.T, pool *pgxpool.Pool, tmpl, dir, inst string,
	notional float64, openReason, trigger string, pnl []pnlLeg,
	closedAgo time.Duration) int64 {
	t.Helper()
	ctx := context.Background()
	var stratID *int64
	if tmpl != "" {
		var sid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy
			(inst_id,template_ref,state,notional_usd,entered_at,criteria,created_at,venue,direction)
			VALUES($1,$2,'retired',$3,now(),'{}'::jsonb,now(),'okx',$4) RETURNING id`,
			inst, tmpl, notional, dir).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		stratID = &sid
	}
	var execID int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution
		(strategy_ref,inst_id,notional_usd,state,reason_code,created_at)
		VALUES($1,$2,$3,'closed',$4,now()-$5::interval) RETURNING id`,
		stratID, inst, notional, openReason, closedAgo+time.Hour).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	opened := time.Now().Add(-closedAgo - 2*time.Hour)
	closed := time.Now().Add(-closedAgo)
	var pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position
		(execution_id,strategy_ref,inst_id,notional_usd,delta_neutral,opened_at,closed_at,state)
		VALUES($1,$2,$3,$4,true,$5,$6,'closed') RETURNING id`,
		execID, stratID, inst, notional, opened, closed).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	for _, l := range pnl {
		// fin_pnl_net=视图——底账 fin_cashflow（position_ref 直挂仓；
		// source_ref 任意在册 id 形——视图不回读 source 表）。
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow
			(ts,kind,venue,ccy,amount,position_ref,source_ref,source_table,
			 occurred_at,class,account_id,transit)
			VALUES(now(),$1,'okx','USDT',$2,$3,1,'replay_test',now(),'income','okx:trading',false)`,
			l.kind, l.amount, pid); err != nil {
			t.Fatal(err)
		}
	}
	if trigger != "" {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_guard_close
			(position_id,state,trigger_kind,attempts,updated_at,closed_at)
			VALUES($1,'closed',$2,1,now(),now())`, pid, trigger); err != nil {
			t.Fatal(err)
		}
	}
	return pid
}

type pnlLeg struct {
	amount float64
	kind   string
}

func replayNet(legs ...pnlLeg) []pnlLeg { return legs }

// TestReplayVerdictSpectrum 判词全谱——种 11 仓逐一核 verdict 类。
func TestReplayVerdictSpectrum(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	// ok-止盈赢：take_profit + net+10
	replaySeed(t, pool, "dir_perp_mom", "long_perp", "AAA-USDT-SWAP", 50,
		"dir_perp_mom", "dir_take_profit",
		replayNet(pnlLeg{10, "trade_pnl"}, pnlLeg{-0.1, "fee"}), time.Hour)
	// wrong_tp：take_profit 名义实亏
	replaySeed(t, pool, "dir_perp_mom", "long_perp", "BBB-USDT-SWAP", 50,
		"dir_perp_mom", "dir_take_profit",
		replayNet(pnlLeg{-2, "trade_pnl"}), time.Hour)
	// wrong_sl_overband：stop_loss 实亏 -20 超带（0.15×50×1.3=9.75）
	replaySeed(t, pool, "dir_perp_mom", "short_perp", "CCC-USDT-SWAP", 50,
		"dir_perp_mom", "dir_stop_loss",
		replayNet(pnlLeg{-20, "trade_pnl"}), time.Hour)
	// ok-止损带内：stop_loss -7 在带
	replaySeed(t, pool, "dir_perp_mom", "short_perp", "DDD-USDT-SWAP", 50,
		"dir_perp_mom", "dir_stop_loss",
		replayNet(pnlLeg{-7, "trade_pnl"}), time.Hour)
	// forced_loss：strategy_retired -6/-50=-12% 超 -10% 带
	replaySeed(t, pool, "dir_perp_mom", "long_perp", "EEE-USDT-SWAP", 50,
		"", "strategy_retired",
		replayNet(pnlLeg{-6, "trade_pnl"}), time.Hour)
	// ok-强平带内：dd_30d -1
	replaySeed(t, pool, "dir_perp_mom", "long_perp", "FFF-USDT-SWAP", 50,
		"", "dd_30d",
		replayNet(pnlLeg{-1, "trade_pnl"}), time.Hour)
	// hedge_unpaired：funding-hedge 现货腿只买未卖
	replaySeed(t, pool, "funding-hedge", "short_perp_long_spot", "GGG-USDT", 50,
		"", "delta_drift",
		replayNet(pnlLeg{-24, "spot_buy"}, pnlLeg{-0.1, "trade_pnl"}), time.Hour)
	// hedge_paired→ok：现货腿买卖配对净额小
	replaySeed(t, pool, "funding-hedge", "short_perp_long_spot", "HHH-USDT", 50,
		"", "delta_drift",
		replayNet(pnlLeg{-24, "spot_buy"}, pnlLeg{24.1, "spot_sell"}, pnlLeg{-0.1, "trade_pnl"}), time.Hour)
	// no_close_reason：事由双缺
	replaySeed(t, pool, "dir_perp_mom", "long_perp", "III-USDT-SWAP", 50,
		"", "",
		replayNet(pnlLeg{-0.5, "trade_pnl"}), time.Hour)
	// no_pnl：无归集行
	replaySeed(t, pool, "dcd_put", "", "BTC-USDT-261204-66000-P", 50,
		"", "", nil, time.Hour)
	// drill：演练单不入判
	replaySeed(t, pool, "simdrill:cell:x@okx/long_perp#usd=50", "long_perp",
		"JJJ-USDT-SWAP", 50, "simdrill", "dir_stop_loss",
		replayNet(pnlLeg{-7, "trade_pnl"}), time.Hour)

	rep, err := s.ReplayOrders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"ok": 4, "wrong_tp": 1, "wrong_sl_overband": 1, "forced_loss": 1,
		"hedge_unpaired": 1, "no_close_reason": 1, "no_pnl": 1, "drill": 1,
	}
	for k, n := range want {
		if rep.Verdicts[k] != n {
			t.Fatalf("verdict %s=%d want %d（全量=%v）", k, rep.Verdicts[k], n, rep.Verdicts)
		}
	}
	if rep.Closed != 11 || rep.Drill != 1 || rep.Judged != 9 || rep.NoPnl != 1 {
		t.Fatalf("覆盖计数错: %+v", rep)
	}
	// 判错→教训全链：wrong_tp/wrong_sl_overband/forced_loss/
	// hedge_unpaired/no_close_reason 五簇各应起草 pending（签名
	// replay:<verdict>:<template>——dir_perp_mom 三簇+funding-hedge
	// 一簇）。
	if len(rep.Lessons) != 5 {
		t.Fatalf("教训起草数=%d want 5（簇=%v）", len(rep.Lessons), rep.Verdicts)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_eng_lesson
		WHERE status='pending' AND signature LIKE 'replay:%'`).Scan(&n); err != nil || n != 5 {
		t.Fatalf("pending 行数=%d err=%v want 5", n, err)
	}
	// 载荷四件钉：判词/对照/仓证据列。
	var payload []byte
	if err := pool.QueryRow(ctx, `SELECT numbers FROM fin_eng_lesson
		WHERE signature='replay:wrong_tp:dir_perp_mom'`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	for _, kw := range []string{"wrong_tp", "counterfactual", "positions", "window_days"} {
		if !strings.Contains(string(payload), kw) {
			t.Fatalf("载荷缺键 %s: %s", kw, payload)
		}
	}
	// 复盘行留账。
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='复盘' AND note LIKE '%窗=30d%'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("复盘行缺: n=%d err=%v", n, err)
	}
}

// TestReplayDedupAndWindow 同签名重扫去重不产（pending 恒挡）+窗外
// 老仓不入扫（closed_at>30d 前不计）。
func TestReplayDedupAndWindow(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	// 窗内判错仓（wrong_tp 簇）。
	replaySeed(t, pool, "dir_perp_mom", "long_perp", "KKK-USDT-SWAP", 50,
		"", "dir_take_profit", replayNet(pnlLeg{-2, "trade_pnl"}), time.Hour)
	// 窗外老仓（40d 前平——不入扫）。
	replaySeed(t, pool, "dir_perp_mom", "long_perp", "LLL-USDT-SWAP", 50,
		"", "dir_take_profit", replayNet(pnlLeg{-2, "trade_pnl"}), 40*24*time.Hour)

	rep1, err := s.ReplayOrders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep1.Closed != 1 || len(rep1.Lessons) != 1 {
		t.Fatalf("首拍: closed=%d lessons=%d want 1/1", rep1.Closed, len(rep1.Lessons))
	}
	rep2, err := s.ReplayOrders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep2.Lessons) != 0 {
		t.Fatalf("同签名重扫复产: lessons=%v", rep2.Lessons)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_eng_lesson
		WHERE signature='replay:wrong_tp:dir_perp_mom'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("去重失效 pending=%d", n)
	}
	// 复盘行每拍一行（账随行——第二拍也落行）。
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='复盘'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("复盘行数=%d want 2", n)
	}
}
