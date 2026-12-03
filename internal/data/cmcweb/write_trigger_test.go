// write_trigger_test.go —— O-54615 条件单触发语义矩阵锚:
// 方向机读（open=bid≥/close=ask≤）/兜底链/陈价 fail-closed/同向 armed
// 唯一拒/过期不执行/取消幂等——全格钦定验收谱。
package cmcweb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// TestTriggerSemantics 方向机读+兜底链纯函数格。
func TestTriggerSemantics(t *testing.T) {
	if !triggerHit("open", 0.31, 0.30) || triggerHit("open", 0.29, 0.30) {
		t.Error("open 应 bid≥trigger 触发")
	}
	if !triggerHit("close", 0.19, 0.20) || triggerHit("close", 0.21, 0.20) {
		t.Error("close 应 ask≤trigger 触发")
	}
	// 兜底链:open=bid→mid→ask;close=ask→mid→bid。
	if px, _ := pickPx("open", 0, 0.5, 0.6); px != 0.5 {
		t.Error("open bid 空应退 mid")
	}
	if px, _ := pickPx("open", 0, 0, 0.6); px != 0.6 {
		t.Error("open bid+mid 空应退 ask")
	}
	if px, _ := pickPx("close", 0.5, 0.4, 0); px != 0.4 {
		t.Error("close ask 空应退 mid")
	}
	if px, _ := pickPx("close", 0.5, 0, 0); px != 0.5 {
		t.Error("close ask+mid 空应退 bid")
	}
	if _, ok := pickPx("open", 0, 0, 0); ok {
		t.Error("价腿全空应不可判")
	}
}

// TestValidateArm armed 基础机闸（空仓净量项不在本面——触发拍判）。
func TestValidateArm(t *testing.T) {
	if err := validateArm(WriteIntent{IntentID: "a1", Direction: "Sell", Quantity: 2500, Mode: "open", TriggerPrice: 0.3}, 5000); err != nil {
		t.Fatalf("open Sell armed 应放行: %v", err)
	}
	if err := validateArm(WriteIntent{IntentID: "a2", Direction: "Buy", Quantity: 2500, Mode: "close", CloseOrderID: "O2-1", TriggerPrice: 0.2}, 5000); err != nil {
		t.Fatalf("close Buy armed 应放行: %v", err)
	}
	if err := validateArm(WriteIntent{IntentID: "a3", Direction: "Buy", Quantity: 2500, Mode: "close", TriggerPrice: 0.2}, 5000); err == nil {
		t.Fatal("close 缺 closeOrderId 应拒")
	}
	if err := validateArm(WriteIntent{IntentID: "a4", Direction: "Buy", Quantity: 100, Mode: "open", TriggerPrice: 0.3}, 5000); err == nil {
		t.Fatal("open Buy 应拒（裸开多永禁）")
	}
}

func armDesk(t *testing.T) (*WriteDesk, context.Context) {
	t.Helper()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(context.Background(), pool, "fin"); err != nil {
		t.Fatal(err)
	}
	d := NewWriteDesk(nil, nil, pool, 1, 5000)
	return d, context.Background()
}

// TestArmLifecycle 武装→同向唯一拒→心跳→陈价 fail-closed→取消幂等→过期。
func TestArmLifecycle(t *testing.T) {
	d, ctx := armDesk(t)
	pool := d.pool
	// 价源种行（新鲜）。
	if _, err := pool.Exec(ctx, `DELETE FROM fin_cmc_prices; INSERT INTO fin_cmc_prices
		(instrument_id,bid_price,ask_price,mid_price,fetched_at) VALUES('X-AFQUL',0.28,0.281,0.2805,now())`); err != nil {
		t.Skipf("fin_cmc_prices 缺席: %v", err)
	}
	// armed 落账——bid=0.28<trigger=0.35 不触发。
	res := d.arm(ctx, WriteIntent{IntentID: "ta1", Direction: "Sell", Quantity: 2500, Mode: "open", TriggerPrice: 0.35})
	if res.Status != "armed" {
		t.Fatalf("armed 落账: %+v", res)
	}
	var st string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_cmc_write_intent WHERE intent_id='ta1'`).Scan(&st); err != nil || st != "armed" {
		t.Fatalf("state 应 armed: %s %v", st, err)
	}
	// expires 缺省≈+24h。
	var exp time.Time
	_ = pool.QueryRow(ctx, `SELECT expires_at FROM fin_cmc_write_intent WHERE intent_id='ta1'`).Scan(&exp)
	if exp.Before(time.Now().Add(23*time.Hour)) || exp.After(time.Now().Add(25*time.Hour)) {
		t.Fatalf("expires 缺省应≈24h: %v", exp)
	}
	// 同向 armed 唯一拒（Sell/open 已挂）。
	res = d.arm(ctx, WriteIntent{IntentID: "ta2", Direction: "Sell", Quantity: 2500, Mode: "open", TriggerPrice: 0.5})
	if res.Status != "rejected" || !strings.Contains(res.Detail, "唯一") && !strings.Contains(res.Detail, "armed 落账败") {
		t.Fatalf("同向 armed 应唯一拒: %+v", res)
	}
	// 反向 armed 放行（Buy/close 异向）。
	res = d.arm(ctx, WriteIntent{IntentID: "ta3", Direction: "Buy", Quantity: 2500, Mode: "close", CloseOrderID: "O2-9", TriggerPrice: 0.2})
	if res.Status != "armed" {
		t.Fatalf("异向 armed 应放行: %+v", res)
	}
	// tick：未触发——armed 仍在+心跳行落。
	beat := map[string]time.Time{}
	d.tickArmed(ctx, beat)
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_cmc_write_intent WHERE intent_id='ta1'`).Scan(&st); err != nil || st != "armed" {
		t.Fatalf("未触发应留 armed: %s", st)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM ops_event WHERE ticket='cmc_write' AND note LIKE 'armed_beat%'`).Scan(&n)
	if n < 1 {
		t.Fatal("armed_beat 心跳行缺")
	}
	// 陈价 fail-closed——价行改陈,再拍 armed 不动+stale 行落。
	_, _ = pool.Exec(ctx, `UPDATE fin_cmc_prices SET fetched_at=now()-interval '10 minutes'`)
	d.tickArmed(ctx, map[string]time.Time{})
	_ = pool.QueryRow(ctx, `SELECT state FROM fin_cmc_write_intent WHERE intent_id='ta1'`).Scan(&st)
	if st != "armed" {
		t.Fatalf("陈价应 fail-closed 留 armed: %s", st)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM ops_event WHERE ticket='cmc_write' AND note LIKE '%fail-closed 不触发%'`).Scan(&n)
	if n < 1 {
		t.Fatal("陈价 fail-closed 量表行缺")
	}
	// 取消幂等。
	tag, _ := pool.Exec(ctx, `UPDATE fin_cmc_write_intent SET state='cancelled' WHERE intent_id='ta1' AND state='armed'`)
	if tag.RowsAffected() != 1 {
		t.Fatal("cancel 翻位败")
	}
	// 过期不执行——armed 行改陈 expires→tick 翻 expired。
	_, _ = pool.Exec(ctx, `UPDATE fin_cmc_write_intent SET expires_at=now()-interval '1 minute' WHERE intent_id='ta3'`)
	d.tickArmed(ctx, map[string]time.Time{})
	_ = pool.QueryRow(ctx, `SELECT state FROM fin_cmc_write_intent WHERE intent_id='ta3'`).Scan(&st)
	if st != "expired" {
		t.Fatalf("过期应翻 expired: %s", st)
	}
}

// TestServeIntentFailClosed 复审#57912②③：坏条件单参数/未知字段
// fail-closed 拒——禁静默退化市价即成交（probe-1 误成交 canon 根修面：
// 旧径 triggerPrice<0/裸 expiresAt/字段名漂移全落市价 execute）。
func TestServeIntentFailClosed(t *testing.T) {
	d, _ := armDesk(t)
	post := func(body string) WriteResult {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/write/intent", strings.NewReader(body))
		d.ServeHTTP(rec, req)
		var res WriteResult
		if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
			t.Fatalf("回执解析: %v body=%s", err, rec.Body.String())
		}
		return res
	}
	base := `"intentId":"fc1","direction":"Sell","quantity":100,"mode":"open"`
	// 负 triggerPrice——旧径静默落市价,现条件单域 arm 拒.
	if res := post(`{` + base + `,"triggerPrice":-0.5}`); res.Status != "rejected" {
		t.Fatalf("负 triggerPrice 应拒: %+v", res)
	}
	// 裸 expiresAt 无 triggerPrice——参数无效同拒,禁市价退化.
	if res := post(`{` + base + `,"expiresAt":"2026-12-04T00:00:00Z"}`); res.Status != "rejected" {
		t.Fatalf("裸 expiresAt 应拒: %+v", res)
	}
	// 未知字段（probe-1 形：字段名漂移静默吞）——DisallowUnknownFields 拒.
	if res := post(`{` + base + `,"triggerPric":0.3}`); res.Status != "rejected" {
		t.Fatalf("未知字段应拒: %+v", res)
	}
	// expiresAt 解析败+正 trigger——armed 域内参数机闸拒.
	if res := post(`{` + base + `,"triggerPrice":0.4,"expiresAt":"not-a-time"}`); res.Status != "rejected" {
		t.Fatalf("expiresAt 解析败应拒: %+v", res)
	}
}

// TestCancelEndpoint /write/cancel 端点真径（复审#57912⑤——取消幂等
// 须过 HTTP 端点非 SQL 直改）：armed→cancelled+幂等重报+非 armed 报
// 现态+未知字段拒+终态落账核对。
func TestCancelEndpoint(t *testing.T) {
	d, ctx := armDesk(t)
	res := d.arm(ctx, WriteIntent{IntentID: "cx1", Direction: "Sell", Quantity: 100, Mode: "open", TriggerPrice: 0.5})
	if res.Status != "armed" {
		t.Fatalf("arm: %+v", res)
	}
	// 非 armed 对照行（submitted 直插）。
	if _, err := d.pool.Exec(ctx, `INSERT INTO fin_cmc_write_intent
		(intent_id,direction,quantity,mode,state) VALUES('cx2','Sell',100,'open','submitted')`); err != nil {
		t.Fatal(err)
	}
	cancel := func(body string) map[string]any {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/write/cancel", strings.NewReader(body))
		d.ServeHTTP(rec, req)
		var m map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
			t.Fatalf("cancel 回执解析: %v body=%s", err, rec.Body.String())
		}
		return m
	}
	if m := cancel(`{"intentId":"cx1"}`); m["status"] != "cancelled" {
		t.Fatalf("armed cancel 应 cancelled: %v", m)
	}
	if m := cancel(`{"intentId":"cx1"}`); m["status"] != "cancelled" {
		t.Fatalf("幂等重报应 cancelled: %v", m)
	}
	if m := cancel(`{"intentId":"cx2"}`); m["status"] != "not_armed" {
		t.Fatalf("非 armed 应 not_armed: %v", m)
	}
	if m := cancel(`{"intentId":"nope"}`); m["status"] != "not_found" {
		t.Fatalf("不存在应 not_found: %v", m)
	}
	if m := cancel(`{"intentId":"cx1","hack":true}`); m["status"] != "rejected" {
		t.Fatalf("未知字段应拒: %v", m)
	}
	// 终态核对——cx1 真落 cancelled（端点径非直改）。
	var st string
	if err := d.pool.QueryRow(ctx,
		`SELECT state FROM fin_cmc_write_intent WHERE intent_id='cx1'`).Scan(&st); err != nil || st != "cancelled" {
		t.Fatalf("cx1 终态应 cancelled: %s %v", st, err)
	}
}
