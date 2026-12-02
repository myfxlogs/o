// skewobserve_test.go —— O-54607 observe 影子档四锚：①度量口径+fail-closed 边界
// ②档位映射 ③量表行写+节流幂等 ④越带场景判决零行为差异（observe 不动作硬实证）。
package okxgrid

import (
	"context"
	"strings"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestSkewDev(t *testing.T) {
	// 口径：I=cb×px, T=inv×target, dev=(I−T)/T——bot1 实录形（I=64.4,T=50→+0.288）。
	dev, ok := skewDev(100, 0.5, 0.0010458, 61555.9)
	if !ok || dev < 0.285 || dev > 0.291 {
		t.Fatalf("dev=%.4f ok=%v want≈+0.288", dev, ok)
	}
	for _, c := range [][4]float64{
		{0, .5, .001, 60000},   // 零投入
		{100, 0, .001, 60000},  // 零 target
		{100, .5, 0, 60000},    // 零库存
		{100, .5, .001, 0},     // 零价
		{100, .5, -.001, 6000}, // 负库存（脏数据不虚构）
	} {
		if _, ok := skewDev(c[0], c[1], c[2], c[3]); ok {
			t.Fatalf("degenerate %v 应不可判", c)
		}
	}
}

func TestSkewTierOf(t *testing.T) {
	for _, c := range []struct {
		dev, band float64
		want      skewTier
	}{
		{0.10, 0.4, tierIn}, {0.40, 0.4, tierIn}, {-0.10, 0.4, tierIn},
		{0.45, 0.4, tierOver}, {0.79, 0.4, tierOver},
		{0.81, 0.4, tierExtreme}, {1.50, 0.4, tierExtreme},
		{-0.45, 0.4, tierUnder}, {-0.90, 0.4, tierUnder},
	} {
		if got := skewTierOf(c.dev, c.band); got != c.want {
			t.Fatalf("dev=%.2f band=%.1f got=%d want=%d", c.dev, c.band, got, c.want)
		}
	}
	// 假想文案与蓝本 §3.1 档位语义对拍
	if !strings.Contains(tierOver.hypo(), "禁加仓方向") || !strings.Contains(tierOver.hypo(), "收割阈下调") {
		t.Fatalf("over 假想缺 tighten 语义: %s", tierOver.hypo())
	}
	if !strings.Contains(tierExtreme.hypo(), "提前平判候选") {
		t.Fatalf("extreme 假想缺 flatten 语义: %s", tierExtreme.hypo())
	}
	for _, tr := range []skewTier{tierOver, tierExtreme, tierUnder} {
		if !strings.Contains(tr.hypo(), "observe只记不执") {
			t.Fatalf("假想文案缺只记不执注: %s", tr.hypo())
		}
	}
}

// skewFixture——夹具与 launchFixture 同形（pool+fin 迁移+cfg 装载+键种子+清场）。
func skewFixture(t *testing.T) (context.Context, *Runner) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DELETE FROM fin_bot_order WHERE inst_id='SK-USDT'`,
		`DELETE FROM ops_event WHERE ticket='grid_skew_observe'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM fin_bot_order WHERE inst_id='SK-USDT'`)
		pool.Exec(ctx, `DELETE FROM ops_event WHERE ticket='grid_skew_observe'`)
	})
	for k, v := range map[string]string{
		"grid.inventory.target_base_pct": "0.5",
		"grid.inventory.band_pct":        "0.4",
		"grid.inventory.action":          "observe",
	} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return ctx, &Runner{pool: pool, cfg: cfg}
}

// TestSkewObserveWrite——越带落量表行（tier/hypo/54605 锚三要素在）；同态节流不重落；档变再落。
func TestSkewObserveWrite(t *testing.T) {
	ctx, r := skewFixture(t)
	over := snapRow{invest: 100, baseSz: 0.0012, runPx: 62000} // I=74.4 dev=+.488>tier over
	r.skewObserve(ctx, 9001, "algo9001", "SK-USDT", over)
	var note string
	if err := r.pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE ticket='grid_skew_observe' AND note LIKE 'bot#9001 %'`).Scan(&note); err != nil {
		t.Fatalf("observe 行缺: %v", err)
	}
	for _, want := range []string{"tier=over", "假想:禁加仓方向", "ref=54605"} {
		if !strings.Contains(note, want) {
			t.Fatalf("note 缺 %q: %s", want, note)
		}
	}
	r.skewObserve(ctx, 9001, "algo9001", "SK-USDT", over) // 同态——节流不重落
	var n int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='grid_skew_observe' AND note LIKE 'bot#9001 %'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("节流败 n=%d err=%v", n, err)
	}
	extr := snapRow{invest: 100, baseSz: 0.0015, runPx: 62000} // I=93 dev=+.86>2×band
	r.skewObserve(ctx, 9001, "algo9001", "SK-USDT", extr)
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='grid_skew_observe' AND note LIKE 'bot#9001 %'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("档变未再落 n=%d err=%v", n, err)
	}
	if err := r.pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE ticket='grid_skew_observe' AND note LIKE 'bot#9001 %' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil ||
		!strings.Contains(note, "tier=extreme") || !strings.Contains(note, "提前平判候选") {
		t.Fatalf("extreme 行缺: %v %s", err, note)
	}
	// 带内同态收敛后回带——dev 落带内也要记账（翻转事件）
	in := snapRow{invest: 100, baseSz: 0.001, runPx: 50000} // I=50 dev=0
	r.skewObserve(ctx, 9001, "algo9001", "SK-USDT", in)
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='grid_skew_observe' AND note LIKE 'bot#9001 %'`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("回带翻转未落 n=%d err=%v", n, err)
	}
}

// TestSkewObserveZeroVerdictDiff——越带场景跑完整判决拍，硬断言零行为差异：
// fin_bot_order 状态不变+零判例行+ad 零触碰（nil adapter 不炸即证无 venue 调用）。
func TestSkewObserveZeroVerdictDiff(t *testing.T) {
	ctx, r := skewFixture(t)
	var botID int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_bot_order
		(venue,inst_id,algo_id,algo_ord_type,params,state,launched_at)
		VALUES('okx','SK-USDT','algo9001','grid',
		'{"maxPx":70658.7,"minPx":53276.2,"gridNum":63,"quoteSz":100,"runType":"1","source":"test"}',
		'launched',now()-interval '1 hour') RETURNING id`).Scan(&botID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_bot_equity_snap
		(bot_id,algo_id,inst_id,ts,investment,grid_profit,float_profit,total_pnl,trade_num,arbitrage_num,run_px,fee,details)
		VALUES($1,'algo9001','SK-USDT',now(),100,0.5,-2.0,-1.5,40,8,61555.9,0,
		'{"curBaseSz":"0.0012","runPx":"62000"}')`, botID); err != nil {
		t.Fatal(err)
	}
	if err := r.verdictBots(ctx); err != nil {
		t.Fatal(err)
	}
	// ①observe 行在（越带 tier=over——dev=(0.0012×62000−50)/50=+.488）
	var n int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='grid_skew_observe' AND note LIKE 'bot#%'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("observe 行数 n=%d err=%v", n, err)
	}
	// ②bot 状态零变更（observe 不动作）
	var st string
	if err := r.pool.QueryRow(ctx,
		`SELECT state FROM fin_bot_order WHERE id=$1`, botID).Scan(&st); err != nil || st != "launched" {
		t.Fatalf("bot 状态漂移 state=%s err=%v", st, err)
	}
	// ③零判例行（判官判词不受 observe 影响——age<warmup 判官本判 hold）
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE seat='okxgrid' AND event='判例' AND note LIKE '%SK-USDT%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("越带场景产生判例行 n=%d err=%v——observe 污染判词", n, err)
	}
}
