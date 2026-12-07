package lifecycle

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func seedGridStrategy(t *testing.T, r *Runner, inst, state, evidence string, enteredAgo string) int64 {
	t.Helper()
	ctx := context.Background()
	var eid, pid, sid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES($1,'grid_spot','grid_spot',0.08,'proposed','{}',$2::jsonb) RETURNING id`, inst, evidence).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,$2,'grid_spot',0.08) RETURNING id`, eid, inst).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,proposal_ref,state,notional_usd,direction,entered_at)
		VALUES($1,'grid_spot',$2,$3,50,'grid_spot',now()-$4::interval) RETURNING id`,
		inst, pid, state, enteredAgo).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	return sid
}

func addGridBar(t *testing.T, r *Runner, inst string, ts time.Time, o, h, l, c float64) {
	t.Helper()
	if _, err := r.pool.Exec(context.Background(), `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES('okx',$1,'1D',$2,$3,$4,$5,$6,1,1,true)`, inst, ts, o, h, l, c); err != nil {
		t.Fatal(err)
	}
}

func gridEvidence(lo, hi float64, n int, capital float64) string {
	return fmt.Sprintf(`{"band_lo":%v,"band_hi":%v,"n_lines":%d,"capital":%v,"line_notional_usd":%v,"fee_rt":0.001}`,
		lo, hi, n, capital, capital/float64(n))
}

// O-70410 锚①：grid_spot paper 真撮合——初始化市价买/限买/限卖 trade 行
// 载价量费滑点，权益 pnl 非零；重放幂等不重记账。
func TestGridPaperAccountingFillsAndIdempotent(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	inst := "GRIDT-USDT"
	sid := seedGridStrategy(t, r, inst, "paper", gridEvidence(90, 110, 4, 200), "4 days")
	base := time.Now().UTC().Add(-72 * time.Hour)
	addGridBar(t, r, inst, base, 100, 100.5, 99.5, 100)
	addGridBar(t, r, inst, base.Add(24*time.Hour), 100, 105.2, 99.8, 104.8)
	addGridBar(t, r, inst, base.Add(48*time.Hour), 104.8, 105.5, 99.9, 104)
	if err := r.gridPaperAccounting(ctx); err != nil {
		t.Fatal(err)
	}
	var buyN, sellN int
	if err := r.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE detail->>'side'='buy'),
		count(*) FILTER (WHERE detail->>'side'='sell')
		FROM fin_paper_fill WHERE strategy_id=$1 AND kind='trade'`, sid).Scan(&buyN, &sellN); err != nil {
		t.Fatal(err)
	}
	if buyN < 2 || sellN != 1 {
		t.Fatalf("撮合成交谱错 buy=%d sell=%d（初始化买+限卖/限买应出现）", buyN, sellN)
	}
	var fillPx, qty, fee, slip float64
	if err := r.pool.QueryRow(ctx, `SELECT (detail#>>'{fill_px}')::float8,(detail#>>'{qty}')::float8,
		(detail#>>'{fee_usd}')::float8,(detail#>>'{slippage_bps}')::float8
		FROM fin_paper_fill WHERE strategy_id=$1 AND kind='trade' AND detail->>'side'='buy'
		ORDER BY id LIMIT 1`, sid).Scan(&fillPx, &qty, &fee, &slip); err != nil {
		t.Fatal(err)
	}
	if fillPx <= 0 || qty <= 0 || fee <= 0 || slip <= 0 {
		t.Fatalf("trade 行价量费滑点缺: px=%v qty=%v fee=%v slip=%v", fillPx, qty, fee, slip)
	}
	if qty < 0.128204 || qty > 0.128206 { // 50/Σ(90,95,100,105)——paper 配额 50 非 evidence 回放规模 200
		t.Fatalf("grid 档量错 qty=%v（应=paper notional/Σ下沿买价）", qty)
	}
	var qtyKinds int
	if err := r.pool.QueryRow(ctx, `SELECT count(DISTINCT round((detail#>>'{qty}')::numeric,10))
		FROM fin_paper_fill WHERE strategy_id=$1 AND kind='trade' AND detail->>'side'='buy'`, sid).Scan(&qtyKinds); err != nil {
		t.Fatal(err)
	}
	if qtyKinds != 1 {
		t.Fatalf("OKX singleAmt 语义破：买档量应恒定 qtyKinds=%d", qtyKinds)
	}
	var sellSlip float64
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(max((detail#>>'{slippage_bps}')::float8),0)
		FROM fin_paper_fill WHERE strategy_id=$1 AND kind='trade' AND detail->>'side'='sell'`, sid).Scan(&sellSlip); err != nil {
		t.Fatal(err)
	}
	if sellSlip != 0 {
		t.Fatalf("限价卖单虚构滑点 slip=%v（网格挂单不越限）", sellSlip)
	}
	var pnlN int
	var net float64
	if err := r.pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(amount_usd),0) FROM fin_paper_fill
		WHERE strategy_id=$1 AND kind='pnl'`, sid).Scan(&pnlN, &net); err != nil {
		t.Fatal(err)
	}
	if pnlN != 3 || net == 0 {
		t.Fatalf("权益仿真行错 n=%d net=%v（每棒一笔且非零）", pnlN, net)
	}
	var before int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_paper_fill WHERE strategy_id=$1`, sid).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := r.gridPaperAccounting(ctx); err != nil {
		t.Fatal(err)
	}
	var after int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_paper_fill WHERE strategy_id=$1`, sid).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("重放不幂等 before=%d after=%d", before, after)
	}
}

// O-70410 锚②：probe 态入证据通道——grid/通用 funding 两臂都扫 probe。
func TestPaperAccountingProbeScanned(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	inst := "GRIDP-USDT"
	sid := seedGridStrategy(t, r, inst, "probe", gridEvidence(90, 110, 4, 200), "2 days")
	addGridBar(t, r, inst, time.Now().UTC().Add(-24*time.Hour), 100, 100.5, 99.5, 100)
	if err := r.gridPaperAccounting(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_paper_fill WHERE strategy_id=$1 AND kind='trade'`, sid).Scan(&n); err != nil || n == 0 {
		t.Fatalf("probe grid 未入撮合通道 n=%d err=%v", n, err)
	}
	var fsid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,entered_at)
		VALUES('PROBE-USDT-SWAP','funding-hedge','probe',100,'short_perp_long_spot',now()-interval '2 hours') RETURNING id`).Scan(&fsid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate)
		VALUES(now()-interval '1 hour','PROBE-USDT-SWAP',0.01)`); err != nil {
		t.Fatal(err)
	}
	if err := r.paperAccounting(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_paper_fill
		WHERE strategy_id=$1 AND kind='funding'`, fsid).Scan(&n); err != nil || n != 1 {
		t.Fatalf("probe funding 未入证据通道 n=%d err=%v", n, err)
	}
}

// O-70410 锚③：paper→probe 晋级评估路径跑通——grid 权益序列满时长/净额/
// 回撤+confLB+进入条件后真迁移（live 闸不在本票范围）。
func TestGridPaperPromotionPath(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	inst := "GRIDUP-USDT"
	sid := seedGridStrategy(t, r, inst, "paper", gridEvidence(80, 120, 8, 200), "9 days")
	base := time.Now().UTC().Add(-8 * 24 * time.Hour)
	addGridBar(t, r, inst, base, 100, 100.2, 99.8, 100)
	px := 100.0
	for i := 1; i < 8; i++ {
		open := px
		px += 0.5
		addGridBar(t, r, inst, base.Add(time.Duration(i)*24*time.Hour), open, px+0.1, px-0.1, px)
	}
	if err := r.gridPaperAccounting(ctx); err != nil {
		t.Fatal(err)
	}
	var pnlN int
	var net float64
	if err := r.pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(amount_usd),0) FROM fin_paper_fill
		WHERE strategy_id=$1 AND kind='pnl'`, sid).Scan(&pnlN, &net); err != nil {
		t.Fatal(err)
	}
	if pnlN != 8 || net <= 0.01 {
		t.Fatalf("晋级前置证据不足 n=%d net=%v", pnlN, net)
	}
	if err := r.promote(ctx, 0, 0.01, 100, false); err != nil {
		t.Fatal(err)
	}
	if got := stratState(t, r, sid); got != "probe" {
		t.Fatalf("晋级路径未走通 state=%s（net=%v n=%d）", got, net, pnlN)
	}
}
