package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-52776 夹具：两族（名义 250/50 混合、跨 3 日、多空混合）+真钱 4 笔
// 跨 2 入场日——断言 r_d 名义归一、聚类 N、R 倍数、判读词、sim 排除、
// 指纹稳定（同数据两拍不重报）。
func TestFamEdgeBeatFixture(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	day0 := time.Now().UTC().Truncate(24 * time.Hour)
	at := func(d int, h int) time.Time { return day0.AddDate(0, 0, d).Add(time.Duration(h) * time.Hour) }

	mkStrat := func(inst, tmpl, dir, venue string, notional float64, created time.Time, state string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,
			notional_usd,direction,venue,created_at) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			inst, tmpl, state, notional, dir, venue, created).Scan(&id); err != nil {
			t.Fatalf("strategy %s: %v", inst, err)
		}
		return id
	}
	mkExit := func(sid int64, ts time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy_transition(strategy_id,from_state,to_state,reason,ts)
			VALUES($1,'paper','retired','fixture',$2)`, sid, ts); err != nil {
			t.Fatalf("transition: %v", err)
		}
	}
	mkFill := func(sid int64, inst string, kind string, amt float64, ts time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd,ts)
			VALUES($1,$2,$3,$4,$5)`, sid, kind, inst, amt, ts); err != nil {
			t.Fatalf("fill: %v", err)
		}
	}

	// ── 族A dir_perp_mom：4 策略纸面期恰覆盖 D-3..D-1（created D-3/D-2/D-1，
	// 离开 paper=D-1）→窗内 n_d>0 日恰 3 日。
	a1 := mkStrat("A1-USDT", "dir_perp_mom", "short_perp", "okx", 250, at(-3, 8), "retired")
	a2 := mkStrat("A2-USDT", "dir_perp_mom", "long_perp", "okx", 50, at(-3, 8), "retired")
	a3 := mkStrat("A3-USDT", "dir_perp_mom", "short_perp", "okx", 250, at(-2, 8), "retired")
	a4 := mkStrat("A4-USDT", "dir_perp_mom", "long_perp", "okx", 50, at(-1, 8), "retired")
	for _, s := range []int64{a1, a2, a3, a4} {
		mkExit(s, at(-1, 15))
	}
	// n_d：D-3=300(A1+A2) D-2=550(+A3) D-1=600(+A4)
	mkFill(a1, "A1-USDT", "pnl", 200, at(-3, 10))
	mkFill(a2, "A2-USDT", "pnl", -50, at(-3, 11))
	mkFill(a1, "A1-USDT", "pnl", -100, at(-2, 10))
	mkFill(a3, "A3-USDT", "fee", 25, at(-2, 11)) // fee kind 入列实证
	mkFill(a2, "A2-USDT", "pnl", 30, at(-1, 10))
	mkFill(a4, "A4-USDT", "pnl", 20, at(-1, 11))
	mkFill(a3, "A3-USDT", "pnl", 10, at(-1, 12))
	// 日 pnl：D-3=150 r=0.5；D-2=-75 r=-0.13636；D-1=60 r=0.1

	// ── 真钱 4 笔跨 2 入场日（notional 50×stop0.15→每笔风险 7.5）
	mkPos := func(sid int64, inst string, notional float64, opened, closed time.Time, net float64) {
		t.Helper()
		var xid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
			VALUES($1,$2,$3,'closed') RETURNING id`, sid, inst, notional).Scan(&xid); err != nil {
			t.Fatalf("exec: %v", err)
		}
		var pid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at,closed_at)
			VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, xid, sid, inst, notional, opened, closed).Scan(&pid); err != nil {
			t.Fatalf("position: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at,account_id)
			VALUES('trade_pnl','okx','USDT',$1,$2,$2,'fin_position',$3,'okx:trading')`, net, pid, closed); err != nil {
			t.Fatalf("cashflow: %v", err)
		}
	}
	mkPos(a1, "A1-USDT", 50, at(-4, 9), at(-2, 9), -7.50) // R=-1.0 入场日D-4
	mkPos(a1, "A1-USDT", 50, at(-4, 9), at(-1, 9), 3.75)  // R=+0.5 入场日D-4
	mkPos(a2, "A2-USDT", 50, at(-4, 9), at(-1, 9), -7.50) // R=-1.0 入场日D-4
	mkPos(a1, "A1-USDT", 50, at(-3, 9), at(-1, 9), 7.50)  // R=+1.0 入场日D-3
	// venue='sim' 仓必须排除（策略纸面期在窗外不扰纸簿）
	asim := mkStrat("SIM-USDT", "dir_perp_mom", "short_perp", "sim", 999, at(-40, 8), "retired")
	mkExit(asim, at(-35, 8))
	mkPos(asim, "SIM-USDT", 50, at(-4, 9), at(-2, 9), -100)

	// ── 族B mt5_dir_mom：1 策略同窗 3 日，无真钱仓
	b1 := mkStrat("B1-MT5", "mt5_dir_mom", "short_perp", "mt5", 50, at(-3, 8), "retired")
	mkExit(b1, at(-1, 15))
	mkFill(b1, "B1-MT5", "pnl", 10, at(-3, 10))
	mkFill(b1, "B1-MT5", "pnl", -5, at(-2, 10))

	svc := coreService{pool: pool}
	svc.famEdgeBeat(ctx, map[string]time.Time{})

	var note string
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='family_edge'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("量表行数=%d err=%v 期 1", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='量表' AND ticket='family_edge' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("note: %v", err)
	}
	t.Logf("量表样例: %s", note)
	for _, seg := range []string{
		"v=", "族证据账:", "dir_perp_mom｜纸簿 N日=3",
		"日均=15.45%", "真簿 平=4 入场日=2", "均R=0.250", "ΣR=-0.50",
		"Σ=$-3.75", "胜=2/4", "判读=证据不足",
		"mt5_dir_mom｜纸簿 N日=3", "真簿 平=0", "判读=证据不足",
		"相关: n/a", "证据非判据",
	} {
		if !strings.Contains(note, seg) {
			t.Fatalf("note 缺段 %q:\n%s", seg, note)
		}
	}
	// sim 仓排除实证：若误收则 平=5
	if strings.Contains(note, "真簿 平=5") {
		t.Fatalf("sim 仓未排除: %s", note)
	}
	// 指纹稳定：同数据二拍不重报
	svc.famEdgeBeat(ctx, map[string]time.Time{})
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='family_edge'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("二拍重报 n=%d err=%v", n, err)
	}
}

// 判读词四态（纯函数）+缺段降级渲染。
func TestFamEdgeVerdictAndNote(t *testing.T) {
	if got := famEdgeVerdict(5, 20, 0.1, 0.5); got != "证据不足" {
		t.Fatalf("平<30 应证据不足: %s", got)
	}
	if got := famEdgeVerdict(40, 10, 0.1, 0.5); got != "证据不足" {
		t.Fatalf("入场日<15 应证据不足: %s", got)
	}
	if got := famEdgeVerdict(40, 20, 0.01, 0.5); got != "真簿下界>0" {
		t.Fatalf("LB>0: %s", got)
	}
	if got := famEdgeVerdict(40, 20, -0.5, -0.01); got != "真簿上界<0" {
		t.Fatalf("UB<0: %s", got)
	}
	if got := famEdgeVerdict(40, 20, -0.1, 0.1); got != "未分胜负" {
		t.Fatalf("跨零: %s", got)
	}

	note := famEdgeNote("deadbeef", []famEdgeFam{{name: "famX"}}, nil)
	for _, seg := range []string{"v=deadbeef", "famX｜纸簿?｜真簿?｜判读=?", "相关: n/a", "证据非判据"} {
		if !strings.Contains(note, seg) {
			t.Fatalf("降级 note 缺段 %q: %s", seg, note)
		}
	}
}

// 族间相关：共同日≥10 出对，<10 不出；rdMap 缺段族跳过。
func TestFamEdgePairs(t *testing.T) {
	mk := func(name string, days int, v float64) famEdgeFam {
		m := map[string]float64{}
		for i := 0; i < days; i++ {
			m[time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("2006-01-02")] = v
		}
		return famEdgeFam{name: name, paper: &famEdgePaperSec{rdMap: m}}
	}
	outs := []famEdgeFam{mk("fa", 12, 0.01), mk("fb", 12, 0.02), mk("fc", 5, 0.03)}
	pairs := famEdgePairs(outs)
	if len(pairs) != 1 || pairs[0].a != "fa" || pairs[0].b != "fb" {
		t.Fatalf("相关对错: %+v", pairs)
	}
	// 全同值→零方差 r=NaN 如实带出（不剔对——读面显 ?）
	if pairs[0].r == pairs[0].r { // NaN!=NaN
		t.Fatalf("同值序列 r 应 NaN: %v", pairs[0].r)
	}
	// 异值对照：fa 递增 fb 同序→r=1
	ma := map[string]float64{}
	mb := map[string]float64{}
	for i := 0; i < 12; i++ {
		d := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("2006-01-02")
		ma[d] = float64(i)
		mb[d] = float64(i) * 2
	}
	outs2 := []famEdgeFam{
		{name: "fa", paper: &famEdgePaperSec{rdMap: ma}},
		{name: "fb", paper: &famEdgePaperSec{rdMap: mb}},
	}
	p2 := famEdgePairs(outs2)
	if len(p2) != 1 || p2[0].r < 0.999 {
		t.Fatalf("共线对 r 应≈1: %+v", p2)
	}
}
