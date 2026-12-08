// earn_tier2_test.go —— O-70470 复审要件：tier2 生产开仓缝真实 Gate 集成桩
// （驳回实证根修验收面——wireEarnTier2→earn.Tier2Yield→dcdexec.Open→
// risk.Gate.Check 全链实证：伞策略 strategy_ref≠0 过 intent_incomplete∧
// 敞口 JOIN fin_strategy 计入；venue 面=dcdexec.Venue 接缝注入复用
// stubDcdVenue 同包件）。
package main

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/earn"
	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

// tier2StubVenueAPI earn.VenueAPI 桩——SavingsBalance 供 tier2Parked
// 活期现读（8000 USDT）；余缝本测不触（开仓径 venue 面走 dcdexec.Venue
// stubDcdVenue 另一缝）。
type tier2StubVenueAPI struct {
	sav, fund float64
}

func (*tier2StubVenueAPI) SavingsPurchase(context.Context, string, float64) error { return nil }
func (v *tier2StubVenueAPI) SavingsRedeem(_ context.Context, _ string, amt float64) error {
	v.sav -= amt
	v.fund += amt
	return nil
}
func (v *tier2StubVenueAPI) SavingsBalance(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`[{"ccy":"USDT","amt":"` + json.Number(fmtFloat(v.sav)).String() + `"}]`), nil
}
func (v *tier2StubVenueAPI) AssetTransfer(_ context.Context, _ string, amt float64, from, to string) (string, string, error) {
	if from == okxexec.AcctFunding {
		v.fund -= amt
	}
	if to == okxexec.AcctFunding {
		v.fund += amt
	}
	return "", "", nil
}
func (*tier2StubVenueAPI) AssetTransferState(context.Context, string, string) (string, error) {
	return "success", nil
}
func (v *tier2StubVenueAPI) FundingAvail(context.Context, string) (float64, error) {
	return v.fund, nil
}

func fmtFloat(f float64) string {
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(f, 'f', 8, 64), "0"), ".")
}

// O-70630 VenueAPI 扩缝桩（BTC 臂备付现读——本测 BTC 臂未启用零调用；
// FundingAvail 并集留上方 v.fund 版——赎回径实读需注入值，零值=0 同义）。
func (tier2StubVenueAPI) TradingAvailBal(context.Context, string) (float64, error) { return 0, nil }

// tier2WireFixture 装配面：迁移+键播种+产品行+闸放行（dcdRejectFixture
// 同先例——本桩面只验开仓缝接线非闸判据；clip=450<闸帽种子 500 不触
// notional_cap，闸帽夹行为 earn 包桩测已覆）。
func tier2WireFixture(t *testing.T) (context.Context, *pgxpool.Pool, *config.Client, *risk.Gate) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 在途让位闸原料清场（共享 schema——他测残 open exec 会误罩本案）。
	if _, err := pool.Exec(ctx,
		`DELETE FROM fin_execution WHERE state='open'`); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"earn.auto_purchase_enabled": "true",
		"earn.tier2_enabled":         "true",
		"earn.tier1_reserve_usd":     "2000",
		"earn.tier2_max_usd":         "4000",
		"earn.tier2_clip_usd":        "450",
		"earn.tier2_min_apr":         "0.05",
		"earn.tier2_min_dist_pct":    "0.08",
		"risk.max_exposure_usd":      "1000000000",
	} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
	// DCD 产品候选行（tier2Candidates 谓词全要件：P 向/USDT 锁仓/≤30d/
	// apr≥阈/dist≥8%——strike 90000 spot 100000=dist 10%；快照 ts=now()
	// 在 72h 新鲜度界内）。
	pid := "BTC-USDT-E2E-T2-P"
	if _, err := pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,
		strike,spot,expiry,annualized_yield,min_size,max_size,raw)
		VALUES(now(),'okx','dcd','BTC-USDT',$1,'P',90000,100000,
		now()+interval '10 days',0.5,10,5000,'{"notionalCcy":"USDT"}')`, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx','BTC-USDT',100000)
		 ON CONFLICT(venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	gate := risk.NewGate(pool, cfg).WithEquity(func(context.Context, string) (float64, error) {
		return 1e6, nil
	})
	return ctx, pool, cfg, gate
}

// TestEarnTier2WireGateSeam 全链实证（复审驳回#80033 根修验收面）：
// worker→spec(伞 strategy_ref)→wireEarnTier2 闭包→dcdexec.Open→真 Gate
// →fin_execution/fin_position 落账。哨兵 0 径对照锚=闸拒 intent_incomplete
// （驳回判词原文复现——修复后同缝必须放行）。
func TestEarnTier2WireGateSeam(t *testing.T) {
	ctx, pool, cfg, gate := tier2WireFixture(t)
	// 对照锚：StrategyRef=0=驳回判词病灶——真 Gate 必拒 intent_incomplete。
	deny := gate.Check(ctx, risk.Intent{StrategyRef: 0, Venue: "okx",
		InstID: "BTC-USDT-E2E-T2-P", Legs: []string{"dcd_put_sell"},
		NotionalUSD: 100, Leverage: 1, Kind: "open"})
	if deny.Allow || deny.Reason != "intent_incomplete" {
		t.Fatalf("哨兵0对照锚失真: %+v", deny)
	}
	w := earn.NewWorker(pool, cfg)
	w.AttachVenue(&tier2StubVenueAPI{sav: 8000})
	wireEarnTier2(w, pool, gate, stubDcdVenue{
		qid:  "Q1",
		traw: json.RawMessage(`[{"ordId":"O1","sCode":"0"}]`),
		sraw: json.RawMessage(`[{"state":"LIVE"}]`),
	})
	if err := w.Tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	// 伞策略行解析（fin_0358 迁移种子——template_ref 键域）。
	var sref int64
	if err := pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='earn_tier2' ORDER BY id LIMIT 1`).Scan(&sref); err != nil {
		t.Fatalf("伞策略行缺席（fin_0358 种子未落）: %v", err)
	}
	// exec 落账断言：strategy_ref=伞行 id∧state=open∧notional=450（clip 闸帽内）。
	var gotRef int64
	var gotState string
	var gotN float64
	if err := pool.QueryRow(ctx, `SELECT strategy_ref,state,notional_usd FROM fin_execution
		WHERE inst_id='BTC-USDT-E2E-T2-P' ORDER BY id DESC LIMIT 1`).
		Scan(&gotRef, &gotState, &gotN); err != nil {
		t.Fatalf("fin_execution 行缺席（开仓缝未通）: %v", err)
	}
	if gotRef != sref || gotState != "open" || gotN != 450 {
		t.Fatalf("exec 行 ref=%d state=%s n=%.0f want ref=%d open 450", gotRef, gotState, gotN, sref)
	}
	// position 同事务落账（dcdexec.Open 尾步）。
	var posN int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_position p
		JOIN fin_execution e ON e.id=p.execution_id
		WHERE e.inst_id='BTC-USDT-E2E-T2-P' AND p.state<>'closed'`).Scan(&posN); err != nil || posN != 1 {
		t.Fatalf("fin_position 行 n=%d err=%v", posN, err)
	}
	// 留痕双行在案（decision 量化+量表）。
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'kind'='earn_tier2'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("decision 行 n=%d err=%v", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE ticket='earn_tier2'`).Scan(&n); err != nil || n < 1 {
		t.Fatalf("量表行 n=%d err=%v", n, err)
	}
}
