package goldtr

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// migrateBoth 测试面跨域（md_klines/md 域表+fin 判据键）——两链并集态
// （dirtrend/dirmom 测试同款先例）。
func migrateBoth(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
}

func seedCfg(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for k, v := range map[string]string{
		"research.goldtr.scan_interval_min":  "240",
		"research.goldtr.entry_lookback":     "60",
		"research.goldtr.exit_lookback":      "20",
		"research.goldtr.replay_days":        "120",
		"research.goldtr.winrate_lb":         "0.05",
		"research.goldtr.min_signal_samples": "2",
		"research.goldtr.hold_days":          "30",
		"research.goldtr.friction_rt":        "0.001",
		"research.goldtr.min_net_apr":        "-1",
		"research.goldtr.symbols":            `["GOLD#"]`,
	} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,$2::jsonb) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
}

// seedCloses 收盘序种子（venue=xmglobal inst=GOLD# 1D 确认棒；
// 末棒 ts=now()-24h 鲜于 stale_h 56h 界）。
func seedCloses(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	inst string, closes []float64) {
	t.Helper()
	base := time.Now().Add(-time.Duration(len(closes)) * 24 * time.Hour)
	for i, px := range closes {
		ts := base.Add(time.Duration(i) * 24 * time.Hour)
		if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
			VALUES('xmglobal',$1,'1D',$2,$3,$3,$3,$3,1,1,true)`,
			inst, ts, px); err != nil {
			t.Fatal(err)
		}
	}
}

// donchianSeries 确定性 Donchian60/20 造形列（n≥181）：
// 段0=20 棒平 100（通道基底）；随后三段循环（升破→跌穿 20 日最低=
// 往返腿样本×3，峰递升 118/122/126 保逐段 60 日真破）；尾段=hover
// 棒悬浮于 20 日最低上方不新破（控在题 age）；可选 tailBreak=跌穿
// 20 日最低题殁列。
func donchianSeries(midHoldBars int, tailBreak bool) []float64 {
	var cl []float64
	push := func(px float64, n int) {
		for k := 0; k < n; k++ {
			cl = append(cl, px)
		}
	}
	ramp := func(a, b float64, n int) {
		for k := 0; k < n; k++ {
			cl = append(cl, a+(b-a)*float64(k+1)/float64(n))
		}
	}
	push(90, 60) // 基底平段（回放窗自 i≥60 起算需深底；低点≥95
	// 永不触 60 日新低=纯多向样本无空破噪声腿）
	for _, seg := range [][3]float64{{90, 120, 95}, {95, 150, 100}, {100, 190, 110}} {
		ramp(seg[0], seg[1], 30) // 升段——跨前峰即 60 日收破（破早=入场早）
		push(seg[1], 8)          // 峰顶持台——min20 抬近峰位=退出在入场上方胜向
		ramp(seg[1], seg[2], 4)  // 跌段 4 棒=跌穿 20 日最低（往返腿结，
		// 但低点>min60=90 不触空破）
		push(seg[2], 5) // 低位平段
	}
	// 尾段：升段穿峰 190→230（ramp 逐棒 60 日收破，末棒=最新破棒 age0；
	// 升段 20 棒=近 20 窗全抬离 110 低棒，题殁列才有穿窗语义）。
	ramp(cl[len(cl)-1], 230, 20)
	if midHoldBars > 0 {
		push(215, midHoldBars) // 悬浮 215——低于峰 230 不新破、高于 20 日
		// 最低（~205 ramp 尾）不殁题=在题续龄（age=悬浮棒数）。
	}
	if tailBreak {
		cl = append(cl, 140) // 收 140<min(近20棒≈146)∧>min60(110)=题殁非空破
	}
	return cl
}

func newRunner(t *testing.T, ctx context.Context) (*Runner, context.Context) {
	pool := testutil.Pool(t)
	migrateBoth(t, ctx, pool)
	for _, tb := range []string{"md_klines", "fin_opp_eval", "fin_proposal"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+tb); err != nil {
			t.Fatal(err)
		}
	}
	seedCfg(t, ctx, pool)
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return NewRunnerVenue(pool, cfg, "xmglobal", "金趋势评估-xm-test"), ctx
}

func lastVerdict(t *testing.T, ctx context.Context, pool *pgxpool.Pool, dir string) (string, string) {
	t.Helper()
	var v, reason string
	err := pool.QueryRow(ctx, `SELECT verdict, COALESCE(evidence->>'reason','') FROM fin_opp_eval
		WHERE inst_id='GOLD#' AND template='gold_donchian' AND direction=$1
		ORDER BY ts DESC LIMIT 1`, dir).Scan(&v, &reason)
	if err != nil {
		t.Fatalf("读最新判词 %s: %v", dir, err)
	}
	return v, reason
}

// TestScanFreshBreakoutProposed 60 日收破当棒=在题 age 0+proposed+
// 反向 counter_signal 行（入场新鲜闸可读龄）。
func TestScanFreshBreakoutProposed(t *testing.T) {
	ctx := context.Background()
	r, _ := newRunner(t, ctx)
	seedCloses(t, ctx, r.pool, "GOLD#", donchianSeries(0, false))
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := lastVerdict(t, ctx, r.pool, "long_perp"); v != "proposed" {
		t.Fatalf("60 破当棒 long 判词=%s 期望 proposed", v)
	}
	var age int
	var known bool
	if err := r.pool.QueryRow(ctx, `SELECT (evidence->>'signal_age_bars')::int,
		(evidence->>'signal_age_known')::boolean FROM fin_opp_eval
		WHERE inst_id='GOLD#' AND direction='long_perp' ORDER BY ts DESC LIMIT 1`).Scan(&age, &known); err != nil {
		t.Fatal(err)
	}
	if !known || age != 0 {
		t.Fatalf("破棒龄 age=%d known=%v 期望 0/true", age, known)
	}
	if v, rs := lastVerdict(t, ctx, r.pool, "short_perp"); v != "rejected" || rs != "counter_signal" {
		t.Fatalf("反向行=%s/%s 期望 rejected/counter_signal", v, rs)
	}
	var np int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_proposal WHERE inst_id='GOLD#'`).Scan(&np); err != nil || np != 1 {
		t.Fatalf("提案数=%d（err=%v）期望 1", np, err)
	}
}

// TestScanMidThesisProposed 悬浮续龄——60 破后 5 棒未破 20 日最低
// =在题 proposed 且 age=5（龄>准入阈归 onset 闸拦，评估臂如实记题）。
func TestScanMidThesisProposed(t *testing.T) {
	ctx := context.Background()
	r, _ := newRunner(t, ctx)
	seedCloses(t, ctx, r.pool, "GOLD#", donchianSeries(5, false))
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := lastVerdict(t, ctx, r.pool, "long_perp"); v != "proposed" {
		t.Fatalf("在题中段 long 判词=%s 期望 proposed", v)
	}
	var age int
	if err := r.pool.QueryRow(ctx, `SELECT (evidence->>'signal_age_bars')::int FROM fin_opp_eval
		WHERE inst_id='GOLD#' AND direction='long_perp' ORDER BY ts DESC LIMIT 1`).Scan(&age); err != nil || age != 5 {
		t.Fatalf("中段龄 age=%d（err=%v）期望 5", age, err)
	}
}

// TestScanExitBreakRejected 收破 20 日最低=题殁——双向 rejected
// no_thesis（dir_signal_flip 结构出场触发件）。
func TestScanExitBreakRejected(t *testing.T) {
	ctx := context.Background()
	r, _ := newRunner(t, ctx)
	seedCloses(t, ctx, r.pool, "GOLD#", donchianSeries(5, true))
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"long_perp", "short_perp"} {
		if v, rs := lastVerdict(t, ctx, r.pool, d); v != "rejected" || rs != "no_thesis" {
			t.Fatalf("题殁 %s 判词=%s/%s 期望 rejected/no_thesis", d, v, rs)
		}
	}
	var np int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_proposal WHERE inst_id='GOLD#'`).Scan(&np); err != nil || np != 0 {
		t.Fatalf("题殁提案数=%d（err=%v）期望 0", np, err)
	}
}

// TestScanFlatNoThesis 平直列零突破=no_thesis 双向拒（零提案）。
func TestScanFlatNoThesis(t *testing.T) {
	ctx := context.Background()
	r, _ := newRunner(t, ctx)
	flat := make([]float64, 181)
	for i := range flat {
		flat[i] = 100 + float64(i%3)*0.01
	}
	seedCloses(t, ctx, r.pool, "GOLD#", flat)
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if v, rs := lastVerdict(t, ctx, r.pool, "long_perp"); v != "rejected" || rs != "no_thesis" {
		t.Fatalf("平列判词=%s/%s 期望 rejected/no_thesis", v, rs)
	}
}

// TestScanProposalDedupe 重扫——提案在挂不重复起草（fingerprint+
// open 提案闸同 dirtrend 径）。
func TestScanProposalDedupe(t *testing.T) {
	ctx := context.Background()
	r, _ := newRunner(t, ctx)
	seedCloses(t, ctx, r.pool, "GOLD#", donchianSeries(0, false))
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var np int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_proposal WHERE inst_id='GOLD#'`).Scan(&np); err != nil || np != 1 {
		t.Fatalf("重扫提案数=%d（err=%v）期望 1", np, err)
	}
}

// TestScanMissingParams 判据缺位 fail-closed 不评估（卡=0）。
func TestScanMissingParams(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	migrateBoth(t, ctx, pool)
	r := NewRunnerVenue(pool, config.New(pool), "xmglobal", "金趋势评估-xm-test")
	if err := r.ScanOnce(ctx); err == nil {
		t.Fatal("缺判据期望返错")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("缺判据产卡=%d（err=%v）期望 0", n, err)
	}
}
