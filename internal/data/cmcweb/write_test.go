// write_test.go —— O-54612 写面机闸矩阵锚:参数闸全谱 fail-closed/歧义处置
// 真值表逐行/台账 intent_id 唯一锁+扫残闭锁+节奏闸跨重启真源。
package cmcweb

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 参数机闸矩阵——spec 件②钦定谱全格（钉死/超帽/reduce-only/模式白名单）。
func TestValidateIntentMatrix(t *testing.T) {
	cases := []struct {
		name  string
		in    WriteIntent
		short float64
		want  string // 空=放行;非空=拒因子串
	}{
		{"open Sell 放行", WriteIntent{"i1", "Sell", 2500, "open", "", 0, ""}, 0, ""},
		{"open Buy 裸多禁", WriteIntent{"i2", "Buy", 100, "open", "", 0, ""}, 0, "裸开多永禁"},
		{"close Buy 放行", WriteIntent{"i3", "Buy", 2500, "close", "O2-1", 0, ""}, 2500, ""},
		{"close Sell 拒", WriteIntent{"i4", "Sell", 100, "close", "O2-1", 0, ""}, 2500, "仅 Buy"},
		{"close 缺归因字段拒", WriteIntent{"i5", "Buy", 100, "close", "", 0, ""}, 2500, "closeOrderId"},
		{"close 超空仓拒", WriteIntent{"i6", "Buy", 2600, "close", "O2-1", 0, ""}, 2500, "空仓净量"},
		{"超单笔帽拒", WriteIntent{"i7", "Sell", 6000, "open", "", 0, ""}, 0, "单笔上限"},
		{"quantity 零拒", WriteIntent{"i8", "Sell", 0, "open", "", 0, ""}, 0, ">0"},
		{"mode 越白名单拒", WriteIntent{"i9", "Sell", 100, "amend", "", 0, ""}, 0, "白名单"},
		{"intentId 缺拒", WriteIntent{"", "Sell", 100, "open", "", 0, ""}, 0, "intentId"},
	}
	for _, c := range cases {
		err := validateIntent(c.in, c.short, 5000)
		if c.want == "" && err != nil {
			t.Errorf("%s: 应放行却拒: %v", c.name, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: 应拒含 %q: err=%v", c.name, c.want, err)
		}
	}
}

func TestPosDiffMatch(t *testing.T) {
	if !posDiffMatch(0, 2500, 2500) || !posDiffMatch(2500, 0, -2500) {
		t.Fatal("正常 diff 不匹配")
	}
	if posDiffMatch(0, 2400, 2500) || posDiffMatch(2500, 100, -2500) {
		t.Fatal("差额容差外误配")
	}
}

func TestShortNetOf(t *testing.T) {
	raw := `{"positions":[{"instrumentId":"X-AFQUL","direction":"Sell","quantity":"2500"},
		{"instrumentId":"X-OTHER","direction":"Sell","quantity":"99"}]}`
	if n := shortNetOf(raw); n != 2500 {
		t.Fatalf("净空仓应 2500（异品种不计）: %.0f", n)
	}
	if n := shortNetOf(`{"positions":[{"instrumentId":"X-AFQUL","direction":"Buy","quantity":"100"}]}`); n != -100 {
		t.Fatalf("Buy 腿应抵减净空仓: %.0f", n)
	}
}

// verdict 真值表——§2.4 处置表逐行机械对拍（posFn 桩注 pre/post 快照）。
func TestVerdictTruthTable(t *testing.T) {
	newDesk := func(postRaw string, postNet float64, postErr error) *WriteDesk {
		d := &WriteDesk{now: time.Now, sleep: func(time.Duration) {}}
		d.posFn = func(context.Context) (string, float64, error) { return postRaw, postNet, postErr }
		return d
	}
	openIn := WriteIntent{"i1", "Sell", 2500, "open", "", 0, ""}
	filled := `{"order":{"orderId":"O2-1","orderStatus":"Filled","filledVWAP":"0.2934","filledQuantity":"2500"}}`
	pre := `{"positions":[]}`
	postFilled := `{"positions":[{"instrumentId":"X-AFQUL","direction":"Sell","quantity":"2500"}]}`

	// 202+Filled+diff 匹配→confirmed
	d := newDesk(postFilled, 2500, nil)
	res, _ := d.verdict(context.Background(), openIn, pre, 202, filled, nil)
	if res.Status != "confirmed" || res.OrderID != "O2-1" {
		t.Fatalf("行①应 confirmed: %+v", res)
	}
	// 202+Filled 但 diff 不符→ambiguous（响应↔快照矛盾）
	d = newDesk(pre, 0, nil)
	res, _ = d.verdict(context.Background(), openIn, pre, 202, filled, nil)
	if res.Status != "ambiguous" {
		t.Fatalf("响应↔快照矛盾应 ambiguous: %+v", res)
	}
	// 400 业务拒+零变动→failed
	d = newDesk(pre, 0, nil)
	res, _ = d.verdict(context.Background(), openIn, pre, 400, `{"errorCode":"CloseReasons.OrderThrottled"}`, nil)
	if res.Status != "failed" {
		t.Fatalf("4xx+零变动应 failed: %+v", res)
	}
	// 传输败+零变动→retryable
	d = newDesk(pre, 0, nil)
	res, _ = d.verdict(context.Background(), openIn, pre, 0, "", context.DeadlineExceeded)
	if res.Status != "retryable" {
		t.Fatalf("传输败+零变动应 retryable: %+v", res)
	}
	// 传输败+diff 匹配→confirmed（执行成功回执丢失）
	d = newDesk(postFilled, 2500, nil)
	res, _ = d.verdict(context.Background(), openIn, pre, 0, "", context.DeadlineExceeded)
	if res.Status != "confirmed" {
		t.Fatalf("传输败+diff匹配应 confirmed: %+v", res)
	}
	// 快照查询失败→ambiguous（禁信任何一方）
	d = newDesk("", 0, context.DeadlineExceeded)
	res, _ = d.verdict(context.Background(), openIn, pre, 202, filled, nil)
	if res.Status != "ambiguous" {
		t.Fatalf("snap 败应 ambiguous: %+v", res)
	}
	// 表外未列情形→ambiguous
	d = newDesk(postFilled, 2500, nil)
	res, _ = d.verdict(context.Background(), openIn, pre, 200, `{"weird":true}`, nil)
	if res.Status != "ambiguous" {
		t.Fatalf("表外情形应 ambiguous 死锁: %+v", res)
	}
}

// 台账幂等锁+扫残闭锁+节奏闸——DB 真件锚。
func TestWriteDeskLedger(t *testing.T) {
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(context.Background(), pool, "fin"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	d := &WriteDesk{pool: pool, now: time.Now}

	// intent_id 唯一锁——同键重入物理拒（台账撞键即拦）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_write_intent(intent_id,direction,quantity,mode,state)
		VALUES('dup-1','Sell',100,'open','submitted')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_write_intent(intent_id,direction,quantity,mode,state)
		VALUES('dup-1','Sell',100,'open','submitted')`); err == nil {
		t.Fatal("intent_id 唯一约束缺——重入未拒")
	}

	// SweepDangling:submitted 残留→ambiguous+全局闭锁。
	d.SweepDangling(ctx)
	var st string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_cmc_write_intent WHERE intent_id='dup-1'`).Scan(&st); err != nil || st != "ambiguous" {
		t.Fatalf("残留应转 ambiguous: %s %v", st, err)
	}
	if locked, why := d.locked(ctx); !locked {
		t.Fatal("扫残后应全局闭锁")
	} else if !strings.Contains(why, "扫残") {
		t.Fatalf("lock_reason 应载扫残由: %q", why)
	}
	// 人工解锁径（唯一出路=人工 UPDATE）——解后 locked() 放行。
	if _, err := pool.Exec(ctx, `UPDATE fin_cmc_write_state SET lockdown=false,lock_reason=NULL WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if locked, _ := d.locked(ctx); locked {
		t.Fatal("人工解锁后仍闭锁")
	}

	// 节奏闸：last_write_at=now→10s 内拒;回拨 11s→放行（跨重启真源=PG 行）。
	if _, err := pool.Exec(ctx, `UPDATE fin_cmc_write_state SET last_write_at=now() WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err := d.throttleCheck(ctx); err == nil {
		t.Fatal("10s 内应拒")
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_cmc_write_state SET last_write_at=now()-interval '11 seconds' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err := d.throttleCheck(ctx); err != nil {
		t.Fatalf("11s 后应放行: %v", err)
	}
}
