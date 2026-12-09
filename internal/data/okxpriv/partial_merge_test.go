package okxpriv

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-97743：account 频道 details[] 部分推送合并——event_update 只载变动
// 币种，采集侧按 ccy 累计合并落行全集（缺席币种不归零）；snapshot
// 首页重置权威全量；frameEventType 留痕帧语义可分。
func TestAccountPartialPushMerge(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM md_account_events WHERE channel='account'`); err != nil {
		t.Fatal(err)
	}
	c := &Collector{pool: pool, lastEq: map[string]float64{}}
	c.rej = newTestRej()

	snap := `{"eventType":"snapshot","curPage":1,"lastPage":true,"arg":{"channel":"account"},"data":[{"details":[
		{"ccy":"TSTE1","eq":"100","eqUsd":"100","cashBal":"90","stgyEq":"10","availBal":"80"},
		{"ccy":"TSTO1","eq":"50","eqUsd":"50","cashBal":"50","stgyEq":"0","availBal":"50"}]}]}`
	upd := `{"eventType":"event_update","arg":{"channel":"account"},"data":[{"details":[
		{"ccy":"TSTO1","eq":"55","eqUsd":"55","cashBal":"55","stgyEq":"0","availBal":"55"}]}]}`
	c.handle(ctx, []byte(snap))
	c.handle(ctx, []byte(upd))

	det := latestAccountDetails(t, ctx, pool)
	// 部分帧不归零：TSTO1=55 新值覆写 + TSTE1=100 缺席保留。
	if got := str(det["TSTO1"], "cashBal"); got != "55" {
		t.Fatalf("TSTO1 cashBal=%q（期望 55——event_update 新值应覆写）", got)
	}
	if got := str(det["TSTE1"], "eq"); got != "100" {
		t.Fatalf("TSTE1 eq=%q（期望 100——缺席币种须保留累计值非归零）", got)
	}
	if got := latestFrameType(t, ctx, pool); got != "event_update" {
		t.Fatalf("frameEventType=%q（期望 event_update——帧语义须留痕可分）", got)
	}

	// 真零在场：event_update 载 TSTO1 全零行——合并后行仍在且值=0
	// （下游 sumRows 跳零=真零判 0，非缺席保留旧值）。
	zero := `{"eventType":"event_update","arg":{"channel":"account"},"data":[{"details":[
		{"ccy":"TSTO1","eq":"0","eqUsd":"0","cashBal":"0","stgyEq":"0","availBal":"0"}]}]}`
	c.handle(ctx, []byte(zero))
	det = latestAccountDetails(t, ctx, pool)
	row, ok := det["TSTO1"]
	if !ok {
		t.Fatal("TSTO1 真零行缺席——零值行须覆写入累计面")
	}
	if got := str(row, "cashBal"); got != "0" {
		t.Fatalf("TSTO1 cashBal=%q（期望 0——真零须落累计值）", got)
	}
	if got := str(det["TSTE1"], "eq"); got != "100" {
		t.Fatalf("TSTE1 eq=%q（真零帧不应影响他币种累计值）", got)
	}

	// snapshot 重置：新快照只载 TSTE1——TSTO1 出册（snapshot=权威全量，
	// 缺席=真零出累计面非保留旧值）。
	snap2 := `{"eventType":"snapshot","curPage":1,"lastPage":true,"arg":{"channel":"account"},"data":[{"details":[
		{"ccy":"TSTE1","eq":"110","eqUsd":"110","cashBal":"100","stgyEq":"10","availBal":"90"}]}]}`
	c.handle(ctx, []byte(snap2))
	det = latestAccountDetails(t, ctx, pool)
	if _, ok := det["TSTO1"]; ok {
		t.Fatal("TSTO1 不应在新快照累计面——snapshot 首页须重置权威全量")
	}
	if got := str(det["TSTE1"], "eq"); got != "110" {
		t.Fatalf("TSTE1 eq=%q（期望 110——新快照值应落）", got)
	}
	if got := latestFrameType(t, ctx, pool); got != "snapshot" {
		t.Fatalf("frameEventType=%q（期望 snapshot）", got)
	}
}

// latestAccountDetails 最近 account 频道行 details[]→ccy 索引。
func latestAccountDetails(t *testing.T, ctx context.Context, pool *pgxpool.Pool) map[string]map[string]json.RawMessage {
	t.Helper()
	var data []byte
	if err := pool.QueryRow(ctx, `SELECT data FROM md_account_events
		WHERE venue='okx' AND channel='account' ORDER BY ts DESC LIMIT 1`).Scan(&data); err != nil {
		t.Fatalf("account 帧行缺席: %v", err)
	}
	var top struct {
		Details []map[string]json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatalf("帧载荷 parse: %v", err)
	}
	out := map[string]map[string]json.RawMessage{}
	for _, r := range top.Details {
		if dc := str(r, "ccy"); dc != "" {
			out[dc] = r
		}
	}
	return out
}

// latestFrameType 最近 account 频道行 frameEventType 留痕值。
func latestFrameType(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var et string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(data->>'frameEventType','') FROM md_account_events
		WHERE venue='okx' AND channel='account' ORDER BY ts DESC LIMIT 1`).Scan(&et); err != nil {
		t.Fatalf("account 帧行缺席: %v", err)
	}
	return et
}
