package main

import (
	"context"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 工单#58664 验收钉①：tradingFundMap 现金基——details 同帧 eq≠cashBal
// 形（upl 浮盈在 eq 不在 cashBal）下返 cashBal 非 eq；帧/REST 两径同口径。
// upl 振荡入 venue 侧=测量错位噪声根，现金基对拍浮盈两侧同不入。
func TestTradingFundMapCashBasis(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM md_account_events WHERE channel IN ('account','balance_and_position')`); err != nil {
		t.Fatal(err)
	}
	// 帧夹具：USDT eq=3010（含 upl+8.82 浮盈）vs cashBal=3001.18 现金基——
	// volatile 仓 upl 振荡只动 eq 不动 cashBal（产线 #58544/#58645 形）
	if _, err := pool.Exec(ctx, `INSERT INTO md_account_events(ts,venue,channel,ccy,inst_id,data)
		VALUES(now(),'okx','account','USD','',
		'{"details":[{"ccy":"USDT","eq":"3010.00","cashBal":"3001.18","eqUsd":"3010.00"},{"ccy":"ETH","eq":"0.5","cashBal":"0.5"}]}'::jsonb)
		ON CONFLICT (venue,channel,ccy,inst_id) DO UPDATE SET ts=EXCLUDED.ts,data=EXCLUDED.data`); err != nil {
		t.Fatal(err)
	}
	m, err := tradingFundMap(ctx, pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := m["USDT"]; got != 3001.18 {
		t.Fatalf("USDT 应取 cashBal=3001.18 现金基非 eq=3010（upl 两侧同不入）: %v", got)
	}
	if got := m["ETH"]; got != 0.5 {
		t.Fatalf("ETH 现货币量=0.5（cashBal）: %v", got)
	}
	// 钉②： upl 巨幅振荡（eq 跳变 ±4）cashBal 恒稳——连读两拍帧变 eq
	// 现金基读数一字不差（产线现金侧不变量残差 +0.31 两拍恒定同构）
	if _, err := pool.Exec(ctx, `UPDATE md_account_events SET data=
		'{"details":[{"ccy":"USDT","eq":"3005.00","cashBal":"3001.18","eqUsd":"3005.00"},{"ccy":"ETH","eq":"0.5","cashBal":"0.5"}]}'::jsonb
		WHERE venue='okx' AND channel='account'`); err != nil {
		t.Fatal(err)
	}
	m2, err := tradingFundMap(ctx, pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := m2["USDT"]; got != 3001.18 {
		t.Fatalf("eq 振荡 −5 后现金基读数应一字不差 3001.18: %v", got)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM md_account_events WHERE channel IN ('account','balance_and_position')`); err != nil {
		t.Fatal(err)
	}
}
