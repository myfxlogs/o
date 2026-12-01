// binance_stream_test.go —— O-50654 锚：WS-API 事件壳消费——
// outboundAccountPosition 快照行+缓存写、balanceUpdate 增量形
// {a,d} 落 free 缓存后快照行照写（消费契约=md_account_events
// user_stream/balance 行+st.balances 双写零改）。
package main

import (
	"context"
	"encoding/json"
	"testing"

	"o/internal/platform/testutil"
)

// 复产取证锚：balanceUpdate 只载变动资产——未播种先落行会把未动资产
// 隐形清零；首个 outboundAccountPosition 全量快照补种后才准写缓存行。
func TestBinanceStreamDeltaBeforeSeedNotPersisted(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	st := &binanceStreamState{balances: map[string][2]float64{}}
	binanceStreamConsume(ctx, pool, st, []byte(
		`{"subscriptionId":0,"event":{"e":"balanceUpdate","E":1700000000001,"a":"USDC","d":"0.1","T":1700000000001}}`))
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM md_account_events
		WHERE venue='binance' AND channel='user_stream'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("未播种增量不得落缓存行——实际 %d", n)
	}
	binanceStreamConsume(ctx, pool, st, []byte(
		`{"subscriptionId":0,"event":{"e":"outboundAccountPosition","E":1700000000002,"B":[{"a":"BTC","f":"1","l":"0"}]}}`))
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM md_account_events
		WHERE venue='binance' AND channel='user_stream'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("全量快照补种后应落一行——实际 %d", n)
	}
}

func TestBinanceStreamConsumeWSAPI(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	st := &binanceStreamState{balances: map[string][2]float64{}}

	// 壳形快照事件——B 行直写缓存+落行。
	binanceStreamConsume(ctx, pool, st, []byte(
		`{"subscriptionId":0,"event":{"e":"outboundAccountPosition","E":1700000000000,"B":[{"a":"BTC","f":"1.0","l":"0.5"},{"a":"USDT","f":"100","l":"0"}]}}`))
	if got := st.balances["BTC"]; got[0] != 1.0 || got[1] != 0.5 {
		t.Fatalf("快照缓存 BTC=%v", got)
	}

	// 增量形 balanceUpdate——free += d 后快照行照写。
	binanceStreamConsume(ctx, pool, st, []byte(
		`{"subscriptionId":0,"event":{"e":"balanceUpdate","E":1700000000001,"a":"BTC","d":"0.25","T":1700000000001}}`))
	if got := st.balances["BTC"]; got[0] != 1.25 || got[1] != 0.5 {
		t.Fatalf("增量后缓存 BTC=%v 期望 {1.25 0.5}", got)
	}

	// 落行实证——最新行 balances.BTC.free=1.25（增量已并入快照）。
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT data FROM md_account_events
		WHERE venue='binance' AND channel='user_stream' AND inst_id='balance'
		ORDER BY ts DESC, ctid DESC LIMIT 1`).Scan(&raw); err != nil {
		t.Fatalf("余额行缺席: %v", err)
	}
	var d struct {
		Balances map[string]struct {
			Free   float64 `json:"free"`
			Locked float64 `json:"locked"`
		} `json:"balances"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if d.Balances["BTC"].Free != 1.25 {
		t.Fatalf("落行 BTC.free=%v 期望 1.25 data=%s", d.Balances["BTC"].Free, raw)
	}

	// 异事件不产行（行数锚——前两行后 executionReport 不增）。
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM md_account_events
		WHERE venue='binance' AND channel='user_stream'`).Scan(&n)
	binanceStreamConsume(ctx, pool, st, []byte(
		`{"subscriptionId":0,"event":{"e":"executionReport","i":1}}`))
	var n2 int
	pool.QueryRow(ctx, `SELECT count(*) FROM md_account_events
		WHERE venue='binance' AND channel='user_stream'`).Scan(&n2)
	if n2 != n {
		t.Fatalf("异事件产行: %d→%d", n, n2)
	}
}
