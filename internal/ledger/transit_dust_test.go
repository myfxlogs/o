package ledger

// transit_dust_test.go —— O-53334 过渡期失明根修锚：
//   - ①在途腿簿记：守恒闸拒孤差+transfer 留痕窗内按额→过渡腿当拍簿
//     （earn 孤降读有赎回证据=镜腿落无升件）；证据陈>24h/超额孤差
//     =无盖照升件（豁免自动过期复报同律）；
//   - ②滞留升件：acct_transfer 净额≠0 且最老腿过 24h→transit_stuck；
//   - ③费尘分级：|残差|≤$2∧可归因费腿Σ→量表行零升件；>$2/不可归因
//     照升；24h 内到期豁免件数载 brief（复报显形）。

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// escN 升件行数（ops_event event='升件' esc_scope 精确扣）。
func escN(t *testing.T, ctx context.Context, r *Runner, scope string) int {
	t.Helper()
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_scope=$1`, scope).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// seedTransfer 写 transfer 留痕凭据（fin_risk_decision——earn 赎回/
// 划转/DCD 结算发起同径；ageS 控陈新——30s inflight 窗须避开）。
func seedTransfer(t *testing.T, ctx context.Context, r *Runner,
	venue, ccy string, amt float64, ageS string) {
	t.Helper()
	intent, _ := json.Marshal(map[string]any{"kind": "transfer",
		"op": "earn_redeem", "venue": venue, "ccy": ccy, "amt": amt})
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_risk_decision
		(ts,intent,decision,reason,config_gen)
		VALUES(now()-$2::interval,$1,'allow','transfer',1)`,
		intent, ageS); err != nil {
		t.Fatal(err)
	}
}

// transitBase 两账户底仓+venue 桩生成器（earn 孤降读在飞形）。
func transitBase(t *testing.T, ctx context.Context, r *Runner) {
	t.Helper()
	for _, e := range []Entry{
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 10, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTransitCoverBooksLeg(t *testing.T) {
	ctx, r := setup(t)
	transitBase(t, ctx, r)
	// earn 账 100→venue 读 0=孤差 -100（对家未动）；赎回留痕 amt=150
	// 5min 前（>30s inflight 窗∧<24h 证据窗）→在途覆盖镜腿当拍落。
	seedTransfer(t, ctx, r, "okx", "USDT", 150, "5 minutes")
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    0,
			{"okx:funding", "USDT"}: 10,
		}, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got := mirrorLegs(t, ctx, r)
	if d := got["okx:earn"] - (-100); d > 1e-6 || d < -1e-6 {
		t.Fatalf("在途覆盖镜腿 earn=%.4f 应=-100（全量 %v）", got["okx:earn"], got)
	}
	// 帧载 transit 标记（审计回放+滞留探测语义锚）。
	var tr bool
	if err := r.pool.QueryRow(ctx, `SELECT (data->>'transit')::bool
		FROM md_account_events WHERE channel='bucket_mirror' AND inst_id='okx:earn'`).Scan(&tr); err != nil {
		t.Fatal(err)
	}
	if !tr {
		t.Fatal("transit 镜腿帧应载 transit=true 标记")
	}
	if n := escN(t, ctx, r, "ledger_diff_okx_USDT"); n != 0 {
		t.Fatalf("在途覆盖后零升件律——ledger_diff esc=%d", n)
	}
	// 对家桶到齐拍——funding +100 守恒成组或续盖，总账 venue 对齐。
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    0,
			{"okx:funding", "USDT"}: 110,
		}, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	var fn float64
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_cashflow
		WHERE account_id='okx:funding' AND ccy='USDT'
		AND kind NOT IN ('earn_in','earn_out')`).Scan(&fn); err != nil {
		t.Fatal(err)
	}
	if d := fn - 110; d > 1e-6 || d < -1e-6 {
		t.Fatalf("结算完成拍 funding 净额=%.4f 应=110", fn)
	}
}

func TestTransitStaleEvidenceUncovered(t *testing.T) {
	ctx, r := setup(t)
	transitBase(t, ctx, r)
	// 留痕陈 25h（过 24h 结算截止窗=证据自动过期）→无盖孤差照升件。
	seedTransfer(t, ctx, r, "okx", "USDT", 150, "25 hours")
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    0,
			{"okx:funding", "USDT"}: 10,
		}, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mirrorLegs(t, ctx, r); len(got) != 0 {
		t.Fatalf("陈证孤差应零镜腿（豁免过期自动回无盖态）got=%v", got)
	}
	if n := escN(t, ctx, r, "ledger_diff_okx_USDT"); n == 0 {
		t.Fatal("陈证孤差应升件 ledger_diff_okx_USDT")
	}
}

func TestTransitOverBudgetUncovered(t *testing.T) {
	ctx, r := setup(t)
	transitBase(t, ctx, r)
	// 孤差 -100 vs 留痕额 50——超 transfer 额度=真钱差嫌疑照升件。
	seedTransfer(t, ctx, r, "okx", "USDT", 50, "5 minutes")
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    0,
			{"okx:funding", "USDT"}: 10,
		}, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mirrorLegs(t, ctx, r); len(got) != 0 {
		t.Fatalf("超额孤差应零镜腿 got=%v", got)
	}
	if n := escN(t, ctx, r, "ledger_diff_okx_USDT"); n == 0 {
		t.Fatal("超额孤差应升件")
	}
}

// dustBase 费尘底仓：okx:trading 账 100 + venue eq 桩。
func dustBase(t *testing.T, ctx context.Context, r *Runner, eq float64) {
	t.Helper()
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT",
		Amount: 100, AccountID: "okx:trading", SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{{"okx:trading", "USDT"}: eq}, nil, nil
	})
}

func seedFeeBill(t *testing.T, ctx context.Context, r *Runner, fee float64) {
	t.Helper()
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,sz,px,raw)
		VALUES('fd-bill-1',now(),'BTC-USDT','SPOT','USDT','trade','fill',100,$1,0,0,0,
		'{"feeCcy":"USDT"}'::jsonb) ON CONFLICT(bill_id) DO UPDATE SET fee=$1`, fee); err != nil {
		t.Fatal(err)
	}
}

func TestFeeDustMetricNoEsc(t *testing.T) {
	ctx, r := setup(t)
	dustBase(t, ctx, r, 98.4) // 账实差 $1.6 超容差 0.5
	seedFeeBill(t, ctx, r, 3) // 费腿Σ$3 可归因——$1.6≤$2阈∧≤$3.5界
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escN(t, ctx, r, "ledger_diff_okx_USDT"); n != 0 {
		t.Fatalf("费尘级残差不应升件 esc=%d", n)
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='ledger_fee_dust'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("费尘应落量表行 1 件 got=%d", n)
	}
	// 同 scope 1h 去重——重拍零新增行。
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='ledger_fee_dust'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("同窗量表行应去重 got=%d", n)
	}
}

func TestFeeDustOverMaxEsc(t *testing.T) {
	ctx, r := setup(t)
	dustBase(t, ctx, r, 97) // 残差 $3.0>$2 尘阈——照升件
	seedFeeBill(t, ctx, r, 10)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escN(t, ctx, r, "ledger_diff_okx_USDT"); n == 0 {
		t.Fatal(">$2 残差应升件")
	}
}

func TestFeeDustUnattributableEsc(t *testing.T) {
	ctx, r := setup(t)
	dustBase(t, ctx, r, 98.4)   // $1.6 残差
	seedFeeBill(t, ctx, r, 0.4) // 费腿Σ$0.4<残差-容差=不可归因→照升件
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escN(t, ctx, r, "ledger_diff_okx_USDT"); n == 0 {
		t.Fatal("不可归因费粒度残差应升件")
	}
}

func TestExpiredExemptReflagVisible(t *testing.T) {
	ctx, r := setup(t)
	// 到期豁免复报显形：豁免 $5 已到期 1h（自动回无盖态）→$4 残差升件
	// note 载到期豁免件数。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_known_residual
		(venue,ccy,account_id,amount_usd,reason,ticket_ref,expires_at,state)
		VALUES('okx','USDT','okx:trading',5,'测试到期豁免','T-x',
		now()-interval '1 hour','active')`); err != nil {
		t.Fatal(err)
	}
	dustBase(t, ctx, r, 96) // $4 残差——到期豁免不抵扣
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escN(t, ctx, r, "ledger_diff_okx_USDT"); n == 0 {
		t.Fatal("到期豁免后残差应升件（豁免过期自动复报）")
	}
	var note string
	if err := r.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='升件' AND esc_scope='ledger_diff_okx_USDT'
		ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "到期豁免复现") {
		t.Fatalf("升件 note 应载到期豁免件数: %s", note[:80])
	}
}
