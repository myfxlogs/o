// t1_test.go —— O-100007 T1 桩测：纯函数面（窗/表/键）+ cohort 册解析+
// K线回填步进（游标/空洞/触底/进度守卫）+ OI/资金费史页落账。
package okxws

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestT1PureFuncs(t *testing.T) {
	if d := t1Window("1m"); d != 90*24*time.Hour {
		t.Fatalf("1m窗=%v want 90d", d)
	}
	if d := t1Window("5m"); d != 365*24*time.Hour {
		t.Fatalf("5m窗=%v want 365d", d)
	}
	if d := t1Window("oi5m"); d != 365*24*time.Hour {
		t.Fatalf("oi5m窗=%v want 365d", d)
	}
	if d := t1Window("fund"); d != 730*24*time.Hour {
		t.Fatalf("fund窗=%v want 730d", d)
	}
	if t1BarMs("1m") != 60_000 || t1BarMs("5m") != 300_000 {
		t.Fatal("周期毫秒错")
	}
	if t1Table("1m") != "md_klines_1m" || t1Table("5m") != "md_klines_5m" || t1Table("1D") != "" {
		t.Fatal("bar→表路由错")
	}
	k := t1SeriesKey("BTC-USDT-SWAP", "1m")
	inst, bar := t1SplitKey(k)
	if inst != "BTC-USDT-SWAP" || bar != "1m" {
		t.Fatalf("键拆分错: %q %q", inst, bar)
	}
	if nullIfEmpty("") != nil || nullIfEmpty("x") == nil {
		t.Fatal("nullIfEmpty 错")
	}
}

// cohort 册解析：app_config md.t0.cohort JSON→inst→mkt 图（md 链迁移——
// app_config bridge 双链同形）。
func TestT1CohortRead(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value,updated_by)
		VALUES('md.t0.cohort','{"members":[{"inst_id":"AAA-USDT-SWAP","mkt":"swap"},
		{"inst_id":"BBB-USDT","mkt":"spot"},{"inst_id":"","mkt":"swap"}]}'::jsonb,'t1test')
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatalf("cohort 播种: %v", err)
	}
	c := NewCollector(pool, nil)
	co, err := c.t1Cohort(ctx)
	if err != nil {
		t.Fatalf("t1Cohort: %v", err)
	}
	if co["AAA-USDT-SWAP"] != "swap" || co["BBB-USDT"] != "spot" || len(co) != 2 {
		t.Fatalf("cohort 图错: %v", co)
	}
}

// K线回填步进桩：首翻页→游标推进+confirm=1 入队+空洞记档；二翻
// no_progress 守卫触底；窗底 done。
func TestT1KlineStepBackfill(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	const inst = "T1K-USDT-SWAP"
	if _, err := pool.Exec(ctx, `DELETE FROM md_t1_backfill WHERE inst_id=$1`, inst); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM md_t1_gap WHERE inst_id=$1`, inst); err != nil {
		t.Fatal(err)
	}
	// 页夹具：3 根 confirm=1（2h 前域——过空洞宽限）+1 根未收线头。
	// 中段挖 3min 洞（1m 周期→missing=2）。
	old := time.Now().UTC().Add(-2 * time.Hour).UnixMilli()
	page := `[["` + fmt.Sprint(old) + `","1","2","0.5","1.5","10","100","0","0"],` +
		`["` + fmt.Sprint(old-60000) + `","1","2","0.5","1.5","10","100","0","1"],` +
		`["` + fmt.Sprint(old-240000) + `","1","2","0.5","1.5","10","100","0","1"],` +
		`["` + fmt.Sprint(old-300000) + `","1","2","0.5","1.5","10","100","0","1"]]`
	calls := 0
	c := NewCollector(pool, nil)
	c.restGet = func(ctx context.Context, path string) (json.RawMessage, error) {
		calls++
		return json.RawMessage(page), nil
	}
	st := &t1State{windowStart: time.Now().UTC().Add(-90 * 24 * time.Hour)}
	c.t1KlineStep(ctx, inst, "1m", st)
	if st.cursorMs == nil || st.pages != 1 {
		t.Fatalf("游标未推进: %+v", st)
	}
	if st.done {
		t.Fatal("窗内页不应触底")
	}
	if got := len(c.queue); got != 3 { // confirm=1 三根入队（未收线头弃）
		t.Fatalf("队列行数=%d want 3", got)
	}
	var gaps int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM md_t1_gap WHERE inst_id=$1 AND bar='1m'`, inst).Scan(&gaps); err != nil || gaps != 1 {
		t.Fatalf("空洞行=%d err=%v want 1", gaps, err)
	}
	// 同页重翻=before 未前进→no_progress 触底守卫。
	c.t1KlineStep(ctx, inst, "1m", st)
	if !st.done || st.lastErr != "no_progress" {
		t.Fatalf("进度守卫失效: done=%v err=%q", st.done, st.lastErr)
	}
	if calls != 2 {
		t.Fatalf("REST 调用=%d want 2", calls)
	}
}

// OI 史页桩：闭桶守卫（在成形桶跳）+缺值 NULL+触底；资金费页：
// realizedRate 权威+md_funding upsert。
func TestT1HistPages(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	const inst = "T1O-USDT-SWAP"
	c := NewCollector(pool, nil)
	c.restGet = func(ctx context.Context, path string) (json.RawMessage, error) {
		return nil, fmt.Errorf("unused")
	}
	now := time.Now().UTC()
	closed := now.Add(-10 * time.Minute).UnixMilli()
	open := now.Add(-1 * time.Minute).UnixMilli() // 在成形桶
	oiPage := fmt.Sprintf(`[["%d","100.5","2.5","301.5"],["%d","bad","x","y"],["%d","200","5","600"]]`,
		closed, open, closed-300000)
	st := &t1State{windowStart: now.Add(-365 * 24 * time.Hour)}
	c.t1OiPage(ctx, inst, st, json.RawMessage(oiPage))
	var n int
	var oi *float64
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM md_oi_hist WHERE inst_id=$1`, inst).Scan(&n); err != nil || n != 2 {
		t.Fatalf("oi_hist 行=%d err=%v want 2（闭桶2行——在成形桶1行弃）", n, err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT oi FROM md_oi_hist WHERE inst_id=$1 AND ts=$2`,
		inst, time.UnixMilli(closed-300000).UTC()).Scan(&oi); err != nil || oi == nil || *oi != 200 {
		t.Fatalf("缺值行应 NULL 不落 0: oi=%v err=%v", oi, err)
	}
	// 资金费页：realizedRate 权威覆写。
	fundPage := fmt.Sprintf(`[{"fundingTime":"%d","fundingRate":"0.0001","realizedRate":"0.0002"}]`,
		closed)
	fst := &t1State{windowStart: now.Add(-730 * 24 * time.Hour)}
	c.t1FundPage(ctx, inst, fst, json.RawMessage(fundPage))
	var rate float64
	if err := pool.QueryRow(ctx,
		`SELECT funding_rate FROM md_funding WHERE inst_id=$1 AND ts=$2`,
		inst, time.UnixMilli(closed).UTC()).Scan(&rate); err != nil || rate != 0.0002 {
		t.Fatalf("realizedRate 未权威: rate=%v err=%v want 0.0002", rate, err)
	}
}

// T1 K线 insertBatch 真库案（O-100007 验收败实证——VALUES($1..$10) 对
// 9 列 9 参=42601 prepare 炸全批：回填 rows_written 照涨而超表零行，
// 且同批 ticks/funding/mark/opttick 连带饿死。本案直喕 insertBatch
// 钉列数/参位对拍——桩测只到 enqueue 层抓不住 prepare 期错）。
func TestT1KlineInsertBatchRealPG(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	inst := "T1KB-TEST-USDT-SWAP"
	if _, err := pool.Exec(ctx, `DELETE FROM md_klines_1m WHERE inst_id=$1`, inst); err != nil {
		t.Fatalf("clean: %v", err)
	}
	c := &Collector{pool: pool}
	ts := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	rows := []rowItem{
		{kline: &klineRow{instID: inst, bar: "1m", ts: ts, o: 1, h: 2, l: 0.5, c: 1.5, vol: 10, volCcy: 100, confirm: true, hist: true}},
		{kline: &klineRow{instID: inst, bar: "5m", ts: ts, o: 1, h: 2, l: 0.5, c: 1.6, vol: 10, volCcy: 100, confirm: false, hist: true}},
		{kline: &klineRow{instID: inst, bar: "1m", ts: ts.Add(time.Minute), o: 1, h: 2, l: 0.5, c: 1.7, vol: 10, volCcy: 100, confirm: true}}, // hist=false=WS 活帧形——落表不入账
	}
	if err := c.insertBatch(ctx, rows); err != nil {
		t.Fatalf("insertBatch T1 kline: %v", err)
	}
	var n1, n5 int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM md_klines_1m WHERE inst_id=$1`, inst).Scan(&n1); err != nil || n1 != 2 {
		t.Fatalf("md_klines_1m 行=%d err=%v want 2", n1, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM md_klines_5m WHERE inst_id=$1`, inst).Scan(&n5); err != nil || n5 != 1 {
		t.Fatalf("md_klines_5m 行=%d err=%v want 1", n5, err)
	}
	// rows_written 真源=批成落账计数：hist 行入账、活帧形不入账。
	if got := c.t1LandedGet(t1SeriesKey(inst, "1m")); got != 1 {
		t.Fatalf("1m 落账计数=%d want 1（hist=1+活帧=0）", got)
	}
	if got := c.t1LandedGet(t1SeriesKey(inst, "5m")); got != 1 {
		t.Fatalf("5m 落账计数=%d want 1", got)
	}
	// t1SaveState 同步：rows_written 写=落账累计非 enqueue 计数。
	ws := time.Now().UTC().Add(-90 * 24 * time.Hour)
	c.t1SaveState(ctx, inst, "1m", &t1State{windowStart: ws, rowsWritten: 999})
	var rw int64
	if err := pool.QueryRow(ctx,
		`SELECT rows_written FROM md_t1_backfill WHERE venue='okx' AND inst_id=$1 AND bar='1m'`,
		inst).Scan(&rw); err != nil || rw != 1 {
		t.Fatalf("rows_written=%d err=%v want 1（同步真账非 enqueue/手填值）", rw, err)
	}
}
