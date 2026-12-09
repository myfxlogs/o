package lifecycle

// probe_funding_gate_test.go —— O-70440 验收锚：probe 径 FundingFlip 族
// 开仓前 funding 预检回归——latest 正租位过 entryCondition、next 预测
// 翻面深负，lifetimeOK 拒开+fin_eval_reject 判词落账。O-79253 域单源
// +openProbe 同口径闸（工单#79253 根修件）的正向缺位补钉——正向对齐
// 开仓案在 carrytrack_test.go TestOpenProbeCarryRealOpen 在案。

import (
	"testing"
)

// 案：funding-hedge probe + next_funding_rate=-0.001（预测翻面 10bps>
// flip_bps=5）→ openProbe 拦截零开仓调用+fin_eval_reject
// lifetime_below_min 判词落账（spec 验收「funding 反签名下开仓尝试被
// pre-open 闸拦截且判词落账」）。latest=+0.0006 保 entryCondition
// fundingEntryGate 同号放行——隔离变量=仅 next 翻面一口径。
func TestOpenProbeCarryFundingFlipPrecheck(t *testing.T) {
	ctx, pool, cfg := setup(t)
	fo := &fakeOpener{}
	r := NewRunner(pool, cfg).AttachOpener(fo)
	seedFlip(t, ctx, r)
	if _, err := pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,next_funding_rate)
		SELECT now()-interval '8 hours'*g,'FHX-USDT-SWAP',0.0006,-0.001
		FROM generate_series(0,9) g`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('FHX-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now())`); err != nil {
		t.Fatal(err)
	}
	r.openProbe(ctx)
	if len(fo.calls) != 0 {
		t.Fatalf("预测翻面 funding-hedge probe 应被 pre-open 闸拦截: %+v", fo.calls)
	}
	var reason string
	if err := pool.QueryRow(ctx, `SELECT reason FROM fin_eval_reject
		WHERE inst_id='FHX-USDT-SWAP' AND reason='lifetime_below_min'`).Scan(&reason); err != nil {
		t.Fatalf("拒开判词应落 fin_eval_reject(lifetime_below_min): %v", err)
	}
}
