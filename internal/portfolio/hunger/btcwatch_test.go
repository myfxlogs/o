// btcwatch_test.go —— O-70350 锚桩测：armed 抑制/阈下静默/上破升件/
// 贴线不刷屏/带外重装再响/下破响/首见阈上补报/价源陈旧上抛/冷启
// 收编跳穿越判。
package hunger

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// btcFixture 探针桩景（fin 迁移——app_config/md_ticks/ops_event 在册；
// cfg 快照面由用例自种键后 Load 刷新）。
func btcFixture(t *testing.T) (*Sensor, *pgxpool.Pool, *config.Client) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return New(pool, cfg), pool, cfg
}

// btcSeedKeys 决策点键面落位+快照刷新（paused/thr/inst 三键——inst 缺省
// 走探针缺省 BTC-USDT-SWAP 不种）。
func btcSeedKeys(t *testing.T, pool *pgxpool.Pool, cfg *config.Client, paused bool, thr float64) {
	t.Helper()
	ctx := context.Background()
	pv := "false"
	if paused {
		pv = "true"
	}
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES
		('hedge.paused',$1::jsonb),('hedge.resume_watch_btc_usd',$2::jsonb)
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`,
		pv, strconv.FormatFloat(thr, 'f', -1, 64)); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
}

// btcSeedPx BTC-USDT-SWAP md_ticks 行定价（venue 缺省 okx——MarkPx
// venue 谓词面同生产）。
func btcSeedPx(t *testing.T, pool *pgxpool.Pool, px float64) {
	t.Helper()
	btcSeedPxInst(t, pool, "BTC-USDT-SWAP", px)
}

// btcSeedPxInst 任意 inst md_ticks 行定价。
func btcSeedPxInst(t *testing.T, pool *pgxpool.Pool, inst string, px float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO md_ticks(ts,venue,inst_id,last,bid,ask)
		VALUES(now(),'okx',$1,$2,$2,$2)
		ON CONFLICT (venue,inst_id) DO UPDATE SET ts=now(),last=EXCLUDED.last,bid=EXCLUDED.bid,ask=EXCLUDED.ask`,
		inst, px); err != nil {
		t.Fatal(err)
	}
}

// btcEscRows 升件行数（esc_scope=hedge.resume_watch 钉域断言）。
func btcEscRows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='hedge.resume_watch'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestBtcWatchPausedSilent 对冲未冻结=watch 失义静默（hedge.paused=false
// →零读价零升件——复 hedge.paused 翻回才武装）。
func TestBtcWatchPausedSilent(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, false, 60000)
	btcSeedPx(t, pool, 61000) // 阈上价在——paused=false 仍须静默
	if err := s.ProbeBtcResumeWatch(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
	if n := btcEscRows(t, pool); n != 0 {
		t.Fatalf("paused=false 不应响: 升件=%d", n)
	}
}

// TestBtcWatchBelowSilent 阈下首见=静默待沿（px<阈→初始化态落账零升件）。
func TestBtcWatchBelowSilent(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, true, 60000)
	btcSeedPx(t, pool, 59000)
	if err := s.ProbeBtcResumeWatch(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
	if n := btcEscRows(t, pool); n != 0 {
		t.Fatalf("阈下首见不应响: 升件=%d", n)
	}
	var raw string
	if err := pool.QueryRow(context.Background(),
		`SELECT value::text FROM app_config WHERE key='hedge.resume_watch_state'`).Scan(&raw); err != nil {
		t.Fatalf("沿态件未落: %v", err)
	}
}

// TestBtcWatchCrossUp 上破阈=升件一响+武装位耗（连拍同侧零重报——
// 贴线 chop 防抖钉件）。
func TestBtcWatchCrossUp(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, true, 60000)
	ctx := context.Background()
	btcSeedPx(t, pool, 59000)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("prime: %v", err)
	}
	btcSeedPx(t, pool, 60100)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("cross: %v", err)
	}
	if n := btcEscRows(t, pool); n != 1 {
		t.Fatalf("上破应响一件: 升件=%d", n)
	}
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='hedge.resume_watch'`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{"上行触价", "60100", "60000", "裁决"} {
		if !strings.Contains(note, frag) {
			t.Fatalf("升件 note 缺 %q: %s", frag, note)
		}
	}
	// 同侧续拍=零重报（武装位已耗——驻留不刷屏）。
	btcSeedPx(t, pool, 60200)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("stay: %v", err)
	}
	if n := btcEscRows(t, pool); n != 1 {
		t.Fatalf("同侧驻留重报: 升件=%d", n)
	}
}

// TestBtcWatchRearmRefire 带外重装再响：首触豁免后 up 已响——V 形
// 浅插（带内）up 向抑制；px 深入带下（≤59700）Below latch 立，再上
// 破=第三响（语义=每次「有意义往返触价」一报）。
func TestBtcWatchRearmRefire(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, true, 60000)
	ctx := context.Background()
	btcSeedPx(t, pool, 59000)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("prime: %v", err)
	}
	btcSeedPx(t, pool, 60100)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("cross1: %v", err)
	}
	if n := btcEscRows(t, pool); n != 1 {
		t.Fatalf("首触上破应响: 升件=%d", n)
	}
	// down 首触免费——下破 60K=第二向首响（决策点双向语义）。
	btcSeedPx(t, pool, 59900)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("down-first: %v", err)
	}
	if n := btcEscRows(t, pool); n != 2 {
		t.Fatalf("down 首触应响: 升件=%d", n)
	}
	// V 形浅插回上（带内 59800→60150，未达带下 59700）→up 向抑制。
	btcSeedPx(t, pool, 59800)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("dip: %v", err)
	}
	btcSeedPx(t, pool, 60150)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("recross-chop: %v", err)
	}
	if n := btcEscRows(t, pool); n != 2 {
		t.Fatalf("带内 V 形不应重响: 升件=%d", n)
	}
	// 深入带下（59600≤59700）Below latch 立→再上破=第三响。
	btcSeedPx(t, pool, 59600)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("deep-dip: %v", err)
	}
	btcSeedPx(t, pool, 60100)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("cross2: %v", err)
	}
	if n := btcEscRows(t, pool); n != 3 {
		t.Fatalf("带外重装再上破应第三响: 升件=%d", n)
	}
}

// TestBtcWatchDownCross 下破阈=down 向响（首触豁免——每向首响免费；
// 首见阈上补报 up 后，下破=down 向首触第二响）。
func TestBtcWatchDownCross(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, true, 60000)
	ctx := context.Background()
	btcSeedPx(t, pool, 60100) // 首见阈上=up 补报一响+down 位立
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("prime-above: %v", err)
	}
	if n := btcEscRows(t, pool); n != 1 {
		t.Fatalf("首见阈上应补报: 升件=%d", n)
	}
	btcSeedPx(t, pool, 59900) // 下破（带内——down 位已立即响）
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("down-cross: %v", err)
	}
	if n := btcEscRows(t, pool); n != 2 {
		t.Fatalf("下破应第二响: 升件=%d", n)
	}
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='hedge.resume_watch' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "下行破价") {
		t.Fatalf("末响应为下行破价: %s", note)
	}
}

// TestBtcWatchStaleFailVisible 价源双腿俱亡（SWAP 陈旧+现货无行）=
// 上抛归槽自报（fail-visible——决策点失明非静默）。
func TestBtcWatchStaleFailVisible(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, true, 60000)
	if _, err := pool.Exec(context.Background(), `INSERT INTO md_ticks(ts,venue,inst_id,last,bid,ask)
		VALUES(now()-interval '2 hours','okx','BTC-USDT-SWAP',60000,60000,60000)
		ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeBtcResumeWatch(context.Background()); err == nil {
		t.Fatal("价源陈旧应上抛")
	}
}

// TestBtcWatchSpotFallback 主源 SWAP 陈旧→现货孪生备源接管（决策点
// =BTC 价位非单 feed——主源断供期 watch 不致盲；note 载实读源）。
func TestBtcWatchSpotFallback(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, true, 60000)
	ctx := context.Background()
	// SWAP 主源陈旧（2h）+现货孪生鲜——备源接管。
	if _, err := pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last,bid,ask)
		VALUES(now()-interval '2 hours','okx','BTC-USDT-SWAP',60000,60000,60000)
		ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts`); err != nil {
		t.Fatal(err)
	}
	btcSeedPxInst(t, pool, "BTC-USDT", 59000)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("fallback prime: %v", err)
	}
	btcSeedPxInst(t, pool, "BTC-USDT", 60100)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("fallback cross: %v", err)
	}
	if n := btcEscRows(t, pool); n != 1 {
		t.Fatalf("备源上破应响: 升件=%d", n)
	}
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='hedge.resume_watch'`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "inst=BTC-USDT ") {
		t.Fatalf("升件 note 未载实读备源 inst=BTC-USDT: %s", note)
	}
}

// TestBtcWatchColdStart 持久态冷启=跳穿越判只收编（停机窗内穿越
// 不可观测在案——重启不双响不漏武装位校准）。
func TestBtcWatchColdStart(t *testing.T) {
	s, pool, cfg := btcFixture(t)
	btcSeedKeys(t, pool, cfg, true, 60000)
	ctx := context.Background()
	// 预置持久态=阈下带外历 latch（模拟上轮运行留下的沿态——新 jsonb
	// 键形 up_fired/down_fired/below/above）。
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value,updated_by)
		VALUES('hedge.resume_watch_state','{"px":59000,"up_fired":true,"down_fired":false,"below":true,"above":false,"ts":"2026-12-07T00:00:00Z"}'::jsonb,'test')`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	btcSeedPx(t, pool, 61000) // 冷启首拍价已阈上——停机窗穿越不可观测不响
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("cold: %v", err)
	}
	if n := btcEscRows(t, pool); n != 0 {
		t.Fatalf("冷启首拍不应响: 升件=%d", n)
	}
	// 次拍同侧=仍不响；回带外再上=新触响。
	btcSeedPx(t, pool, 61200)
	if err := s.ProbeBtcResumeWatch(ctx); err != nil {
		t.Fatalf("stay: %v", err)
	}
	if n := btcEscRows(t, pool); n != 0 {
		t.Fatalf("冷启次拍同侧不应响: 升件=%d", n)
	}
}
