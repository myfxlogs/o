// t1gate_test.go —— O-100021 T1 写面双判闸+批隔离桩测。
// 实证背景：2026-12-11 02:11-02:15Z SG o-core insertBatch 42P01 连丢
// 批——restGet 注入被当 T1 面归属判据（假前提），SG 无 md_1122 表。
package okxws

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func t1GateFakeRest() ScanGet {
	return func(ctx context.Context, path string) (json.RawMessage, error) {
		return json.RawMessage(`[]`), nil
	}
}

// 双判闸矩阵——宿位标记∧表存在实证∧restGet 在册，缺一面闲。
// SG 实证形=fin 域库（app_config/cohort 册在）+md_1122 四表缺席+
// restGet 在册+T1Surface 缺席 → 闸假+订阅面零 series。
func TestT1WriteGateMatrix(t *testing.T) {
	ctx := context.Background()
	sgPool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, sgPool, "fin"); err != nil {
		t.Fatalf("fin migrate: %v", err)
	}
	// cohort 册非空——SG 实证前提（app_config 镜像在册不等于 T1 写域）。
	if _, err := sgPool.Exec(ctx, `INSERT INTO app_config(key,value,updated_by)
		VALUES('md.t0.cohort','{"members":[{"inst_id":"AAA-USDT-SWAP","mkt":"swap"}]}'::jsonb,'t1gatetest')
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatalf("cohort 播种: %v", err)
	}
	// ①SG 装配形：restGet 在册（attachLocalWritePred 同形）+T1Surface 缺席。
	cSG := NewCollector(sgPool, nil)
	cSG.AttachRestGet(t1GateFakeRest())
	if cSG.t1WriteGate(ctx) {
		t.Fatal("SG 形（T1Surface 缺席）闸应假——宿位标记缺一面闲")
	}
	// t1Sync nil-conn 早退实证——闸假时 conn 零接触，series 恒零。
	t1sub := map[string]bool{}
	cSG.t1Sync(ctx, nil, t1sub)
	if len(t1sub) != 0 {
		t.Fatalf("SG 订阅面 series=%d want 0（cohort 非空下零 T1 订阅）", len(t1sub))
	}
	// ②表存在仍不够——宿主标记开但四表缺席恒假（双判另一缺面）。
	cSG2 := NewCollector(sgPool, nil)
	cSG2.AttachRestGet(t1GateFakeRest())
	cSG2.T1Surface = true
	if cSG2.t1WriteGate(ctx) {
		t.Fatal("md_1122 四表缺席闸应假——表存在实证缺一面闲")
	}
	// ③OCI 装配形：md 域迁移四表在册+T1Surface+restGet → 闸真。
	mdPool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, mdPool, "md"); err != nil {
		t.Fatalf("md migrate: %v", err)
	}
	cOCI := NewCollector(mdPool, nil)
	cOCI.AttachRestGet(t1GateFakeRest())
	cOCI.T1Surface = true
	if !cOCI.t1WriteGate(ctx) {
		t.Fatal("OCI 形（宿主标记+表在册+restGet）闸应真——T1 写不受闸影响")
	}
	// ④restGet 缺席恒假——回填读件前提仍是必要条件非充分条件。
	cNoRest := NewCollector(mdPool, nil)
	cNoRest.T1Surface = true
	if cNoRest.t1WriteGate(ctx) {
		t.Fatal("restGet 缺席闸应假")
	}
}

// 批隔离实证——构造「T1 kline 句坏+tick/funding/5m 句好」混批：
// 42P01 缺表毒杀全批旧病→隔离兜底后兄弟句照落、坏句弃计、
// hist 落账计数只认句成。SG 实证形=md_klines_1m 独缺（其余在册）。
func TestInsertBatchStmtIsolation(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t)
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatalf("md migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `DROP TABLE md_klines_1m`); err != nil {
		t.Fatalf("drop md_klines_1m 桩: %v", err)
	}
	c := NewCollector(pool, nil)
	inst := "T1ISO-TEST-USDT-SWAP"
	ts := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	rows := []rowItem{
		{tick: &tickRow{instID: inst, ts: ts, last: 1.5, bid: 1.4, ask: 1.6, vol24h: 100}},
		{funding: &fundingRow{instID: inst, ts: ts, fundingRate: 0.0001,
			nextFundingTs: ts.Add(8 * time.Hour), nextFundingRate: 0.0002}},
		{kline: &klineRow{instID: inst, bar: "1m", ts: ts, o: 1, h: 2, l: 0.5, c: 1.5,
			vol: 10, volCcy: 100, confirm: true, hist: true}}, // 坏句——表缺席 42P01
		{kline: &klineRow{instID: inst, bar: "5m", ts: ts, o: 1, h: 2, l: 0.5, c: 1.6,
			vol: 10, volCcy: 100, confirm: true, hist: true}}, // 好句——表在册
	}
	err := c.insertBatch(ctx, rows)
	if err == nil {
		t.Fatal("部分句败应返 err——静默吞败=假进展同型病")
	}
	// 兄弟句照落：tick/funding/md_klines_5m 三面实证。
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM md_ticks WHERE inst_id=$1`, inst).Scan(&n); err != nil || n != 1 {
		t.Fatalf("md_ticks 行=%d err=%v want 1（坏句不连坐）", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM md_funding WHERE inst_id=$1`, inst).Scan(&n); err != nil || n != 1 {
		t.Fatalf("md_funding 行=%d err=%v want 1（坏句不连坐）", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM md_klines_5m WHERE inst_id=$1`, inst).Scan(&n); err != nil || n != 1 {
		t.Fatalf("md_klines_5m 行=%d err=%v want 1（坏句不连坐）", n, err)
	}
	// hist 落账计数只认句成：5m=1 入账、1m=0 不入账（败句不假进展）。
	if got := c.t1LandedGet(t1SeriesKey(inst, "5m")); got != 1 {
		t.Fatalf("5m 落账计数=%d want 1", got)
	}
	if got := c.t1LandedGet(t1SeriesKey(inst, "1m")); got != 0 {
		t.Fatalf("1m 落账计数=%d want 0（42P01 败句不入账）", got)
	}
}
