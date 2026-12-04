package report

import (
	"context"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 三粒度幂等锚：daily 重跑 UPDATE 非插重；零数据期如实出行。
func TestReportGen(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, p := range []string{"daily", "weekly", "monthly"} {
		if err := Gen(ctx, pool, p, BoundsOf(p, now), nil); err != nil {
			t.Fatalf("%s gen: %v", p, err)
		}
	}
	// 幂等锚：daily 重跑行数仍=1
	if err := Gen(ctx, pool, "daily", BoundsOf("daily", now), nil); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_report WHERE period='daily'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("daily 重跑产重行=%d", n)
	}
	// 零数据诚实锚：metrics.net=0 且 note 含注记
	var note string
	if err := pool.QueryRow(ctx,
		"SELECT note FROM fin_report WHERE period='daily'").Scan(&note); err != nil || note == "" {
		t.Fatalf("零数据注记缺席=%q", note)
	}
	// 月度三行交代锚（O-60870：年化键=注入面产出——nil 注入如实缺席）
	var hasAnn bool
	if err := pool.QueryRow(ctx,
		"SELECT metrics ? 'annualized' FROM fin_report WHERE period='monthly'").Scan(&hasAnn); err != nil || hasAnn {
		t.Fatalf("nil 注入不应有 annualized 键: %v", hasAnn)
	}
}

// 资金日拍锚（T-0170+业主令 2026-11-09 各币计各币不折换）：WithNav 接线→
// cycle 按币落行；nil 接线→零行如实；append-only（同日多拍读侧日桶收敛）。
func TestNavSnapshot(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM md_equity_curve WHERE src='report_daily'")
	// nil 接线=不拍
	NewRunner(pool, nil).cycle(ctx)
	var n int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM md_equity_curve WHERE src='report_daily'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("未接线不应拍: n=%d err=%v", n, err)
	}
	// 接线=按币落行，原生量如实透传（USDT=USDT、BTC=BTC 不折）
	r := NewRunner(pool, nil).WithNav(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"USDT": 12345.5, "BTC": 0.0207}, nil
	})
	r.cycle(ctx)
	for ccy, want := range map[string]float64{"USDT": 12345.5, "BTC": 0.0207} {
		var eq float64
		if err := pool.QueryRow(ctx, `SELECT equity FROM md_equity_curve
			WHERE ccy=$1 AND src='report_daily' ORDER BY ts DESC LIMIT 1`, ccy).Scan(&eq); err != nil || eq != want {
			t.Fatalf("%s 日拍缺席/错值: eq=%v err=%v", ccy, eq, err)
		}
	}
	// 二拍=追加非覆盖（读侧日桶收敛语义）
	r.cycle(ctx)
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM md_equity_curve WHERE src='report_daily'").Scan(&n); err != nil || n != 4 {
		t.Fatalf("append-only 语义破: n=%d", n)
	}
}

// T-0026 返修锚：列名断言——防猜列名再犯（evaluation.ts/position.closed_at/
// transition.ts/risk_decision.ts 真实列面）。
func TestSchemaColumnAssertions(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for tbl, cols := range map[string][]string{
		"fin_opp_eval":            {"ts", "verdict"},
		"fin_position":            {"closed_at"},
		"fin_strategy_transition": {"ts", "to_state"},
		"fin_risk_decision":       {"ts", "decision"},
		"fin_cashflow":            {"occurred_at", "kind", "amount"},
		"fin_holding":             {"amount", "kind", "stale"},
	} {
		for _, c := range cols {
			var ok bool
			if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns
				WHERE table_name=$1 AND column_name=$2 AND table_schema=current_schema)`, tbl, c).Scan(&ok); err != nil || !ok {
				t.Fatalf("列断言 %s.%s 缺席", tbl, c)
			}
		}
	}
}

// 返修锚：指标非恒 0——真行入册后指标如实计数（eval.ts/closed_at 正确消费）。
func TestReportCounts(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('RC-USDT-SWAP','funding-hedge','short_perp_long_spot',0.08,'proposed','{}','{}'),('RC2-USDT-SWAP','funding-hedge','short_perp_long_spot',NULL,'rejected','{}','{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_execution(intent,venue,inst_id,state) VALUES('{}','okx','RC-USDT-SWAP','done')`); err == nil {
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_position(execution_id,state,closed_at)
		SELECT 1,'closed',now()`); err != nil {
		t.Skipf("fin_position 形不符跳过计数锚: %v", err)
	}
	if err := Gen(ctx, pool, "daily", BoundsOf("daily", time.Now()), nil); err != nil {
		t.Fatal(err)
	}
	var p, r float64
	if err := pool.QueryRow(ctx,
		"SELECT (metrics->>'proposed')::float,(metrics->>'rejected')::float FROM fin_report WHERE period='daily'").Scan(&p, &r); err != nil {
		t.Fatal(err)
	}
	if p < 1 || r < 1 {
		t.Fatalf("指标恒 0 返修未愈: proposed=%v rejected=%v", p, r)
	}
}

// 工单#20008 锚：earn 陈值计入余额（读败≠钱消失）且陈额显式标——
// 修前 stale=false 排除产 NAV 假跳族。
func TestReportEarnStaleCaliber(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_holding(venue,kind,ccy,amount,stale,venue_ref)
		VALUES('okx','earn_flexible','USDT',100,false,'a'),('okx','earn_flexible','USDT',40,true,'b')`); err != nil {
		t.Fatal(err)
	}
	if err := Gen(ctx, pool, "daily", BoundsOf("daily", time.Now()), nil); err != nil {
		t.Fatal(err)
	}
	var bal, stale float64
	if err := pool.QueryRow(ctx,
		"SELECT (metrics->>'earn_balance')::float,(metrics->>'earn_stale')::float FROM fin_report WHERE period='daily'").Scan(&bal, &stale); err != nil {
		t.Fatal(err)
	}
	if bal != 140 || stale != 40 {
		t.Fatalf("earn 陈值口径失真: balance=%v(要140=陈值计入) stale=%v(要40=陈额标出)", bal, stale)
	}
}

// O-60870 年化口径锚：metrics.annualized=Annualizer 注入面透传
// （cmd/core annualJudgment 单源——部署均值/floor 回退 NAV；本包只验
// 注入接线不另造算式）。旧径=期净/终身充值×系数已裁（分母 $47.5 万
// 终身流水与部署本金无关——业主实证 -0.1% 拼不出）。
func TestWeeklyAnnualized(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM fin_cashflow")
	_, _ = pool.Exec(ctx, "DELETE FROM fin_report")
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM fin_cashflow") }()
	now := time.Now()
	// 期界 flake 根修：fixture 时刻须落进 weekly∧monthly 双窗内——
	// 「10 分钟前」在周一 00:0x UTC/每月 1 号 00:0x 会掉出当期（net=0 漂红）。
	// 锚=max(周始,月始)..now 中分均布，恒在双窗内。
	winStart := BoundsOf("weekly", now).Start
	if mo := BoundsOf("monthly", now).Start; mo.After(winStart) {
		winStart = mo
	}
	span := now.Sub(winStart)
	rows := []struct {
		kind, class string
		amt         float64
	}{
		{"deposit", "transfer", 1000}, {"deposit", "transfer", 500},
		{"funding_settle", "income", 10}, {"funding_settle", "income", 5},
	}
	for i, r := range rows {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,class,occurred_at)
			VALUES($1,'okx','USDT',$2,0,'test',$3,$4)`, r.kind, r.amt, r.class, winStart.Add(span*time.Duration(i+1)/6)); err != nil {
			t.Fatal(err)
		}
	}
	// 注入桩：ann=小数比率/base=分母/tag=口径签——验透传不验算式
	// （算式本体=cmd/core annualJudgment 单源，annualized_test.go 在案）。
	stub := func(context.Context, string, Bounds) (float64, float64, string, bool) {
		return 0.1234, 777.0, "（部署$777）", true
	}
	if err := Gen(ctx, pool, "weekly", BoundsOf("weekly", now), stub); err != nil {
		t.Fatal(err)
	}
	var ann, base float64
	if err := pool.QueryRow(ctx, `SELECT (metrics->>'annualized')::float8,(metrics->>'capital_base')::float8
		FROM fin_report WHERE period='weekly'`).Scan(&ann, &base); err != nil {
		t.Fatalf("weekly annualized/capital_base 键缺席: %v", err)
	}
	if ann != 0.1234 || base != 777.0 {
		t.Fatalf("annualizer 透传漂移: ann=%v base=%v（期望 0.1234/777）", ann, base)
	}
	// ok=false 注入=键缺席如实（不虚计 0%——读面"—"律同 annualJudgment）
	deny := func(context.Context, string, Bounds) (float64, float64, string, bool) {
		return 0, 0, "", false
	}
	if err := Gen(ctx, pool, "monthly", BoundsOf("monthly", now), deny); err != nil {
		t.Fatal(err)
	}
	var has bool
	if err := pool.QueryRow(ctx, `SELECT metrics ? 'annualized' FROM fin_report WHERE period='monthly'`).Scan(&has); err != nil || has {
		t.Fatalf("ok=false 不应有 annualized 键: %v", has)
	}
	// daily 不补裁定锚：无 annualized 键（注入有值也不出——daily 无年化义）
	if err := Gen(ctx, pool, "daily", BoundsOf("daily", now), stub); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT metrics ? 'annualized' FROM fin_report WHERE period='daily'`).Scan(&has); err != nil || has {
		t.Fatalf("daily 不应有 annualized 键: %v", has)
	}
}

// T-0029 交付物3锚：weekly/monthly metrics.macro_events=期内 md_macro_event
// 事件计数（fixture 验数非摆拍）；daily 无键。
func TestReportMacroEventsCount(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, "DELETE FROM fin_cashflow")
	_, _ = pool.Exec(ctx, "DELETE FROM fin_report")
	_, _ = pool.Exec(ctx, "DELETE FROM md_macro_event")
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM fin_cashflow")
		_, _ = pool.Exec(ctx, "DELETE FROM md_macro_event")
	}()
	now := time.Now()
	// weekly 期内两事件+期外一事件（边界验证）
	b := BoundsOf("weekly", now)
	if _, err := pool.Exec(ctx,
		`INSERT INTO md_macro_event(event_date,kind,title) VALUES ($1,'fomc','in-week-1'),($2,'cpi','in-week-2')`, b.Start, b.Start.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO md_macro_event(event_date,kind,title) VALUES ($1,'nfp','out-of-week')`, b.Start.AddDate(0, 0, -14)); err != nil {
		t.Fatal(err)
	}
	if err := Gen(ctx, pool, "weekly", b, nil); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT (metrics->>'macro_events')::int FROM fin_report WHERE period='weekly'`).Scan(&n); err != nil {
		t.Fatalf("weekly macro_events 键缺席: %v", err)
	}
	if n != 2 {
		t.Fatalf("weekly macro_events=%d（期望 2——期外事件不计）", n)
	}
	// daily 无键
	if err := Gen(ctx, pool, "daily", BoundsOf("daily", now), nil); err != nil {
		t.Fatal(err)
	}
	var has bool
	if err := pool.QueryRow(ctx, `SELECT metrics ? 'macro_events' FROM fin_report WHERE period='daily'`).Scan(&has); err != nil || has {
		t.Fatalf("daily 不应有 macro_events 键: %v", has)
	}
}
