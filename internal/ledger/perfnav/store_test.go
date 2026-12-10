package perfnav

import (
	"context"
	"math/big"
	"testing"
	"time"

	"o/internal/platform/testutil"
)

// store_test.go —— 落账面验收（真 PG 共享 schema）：
//   strike/input/flow/attribution 写读回环 NUMERIC 精确；
//   rejected_incomplete value 列 NULL；epoch 种子行在册
//   （验收④生产回放前置——部署后产库实证由 Land 拍核）。

func storeLeg() InputLeg {
	return leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive)
}

func TestWriteStrikeRoundtrip(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	preEpoch := true
	legs := []InputLeg{
		storeLeg(),
		leg("xm", "110660304", "USD", "500", "0", "1", ScopeActive),
		leg("binance", "main", "BTC", "-0.0687154467", "0.07", "90000", ScopeExcluded),
		func() InputLeg {
			// retired 腿不计 net——pre_epoch_exists 列写读锚隔离变量
			l := leg("exness", "3001157", "DOGE", "295.4", "0", "0.04857", ScopeRetired)
			l.PreEpochExists = &preEpoch
			return l
		}(),
	}
	a, err := Assemble(StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		Legs:             legs, UnitsOutstanding: RatMust("10500"),
		DeployedCapitalUSD: RatMust("8000"),
	})
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if err := WriteStrike(ctx, pool, StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		Legs:             legs, UnitsOutstanding: RatMust("10500"),
		DeployedCapitalUSD: RatMust("8000"),
	}, a); err != nil {
		t.Fatalf("WriteStrike: %v", err)
	}

	got, err := GetStrike(ctx, pool, nd)
	if err != nil {
		t.Fatalf("GetStrike: %v", err)
	}
	if got == nil {
		t.Fatal("strike 未落账")
	}
	if got.State != StrikeOfficial {
		t.Fatalf("state=%s want official", got.State)
	}
	if got.TotalNetAssetsUSD.Cmp(RatMust("10500")) != 0 {
		t.Fatalf("net=%s want 10500", RatDecimal(got.TotalNetAssetsUSD, 8))
	}
	if got.NavPerUnit == nil || got.NavPerUnit.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("npu=%v want 1", got.NavPerUnit)
	}
	if got.InputSnapshotHash == "" {
		t.Fatal("snapshot_hash 空")
	}

	// input 明细：4 腿留痕，excluded 腿 scope_state 可见，
	// pre_epoch_exists 三态列落账（声明 true 透传/未声明 NULL）
	var nIn, nEx int
	var preSet, preNull int
	if err := pool.QueryRow(ctx,
		`SELECT count(*), count(*) FILTER (WHERE scope_state='excluded'),
			count(*) FILTER (WHERE pre_epoch_exists IS TRUE),
			count(*) FILTER (WHERE pre_epoch_exists IS NULL)
		 FROM fin_perf_nav_input WHERE nav_date=$1`,
		"2026-12-11").Scan(&nIn, &nEx, &preSet, &preNull); err != nil {
		t.Fatalf("input count: %v", err)
	}
	if nIn != 4 || nEx != 1 {
		t.Fatalf("input rows=%d excluded=%d want 4/1", nIn, nEx)
	}
	if preSet != 1 || preNull != 3 {
		t.Fatalf("pre_epoch_exists set=%d null=%d want 1/3（三态列落账）", preSet, preNull)
	}

	// 幂等重写：同 nav_date 再写不双行
	if err := WriteStrike(ctx, pool, StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		Legs:             legs, UnitsOutstanding: RatMust("10500"),
	}, a); err != nil {
		t.Fatalf("WriteStrike rewrite: %v", err)
	}
	var nStrike int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_perf_nav_strike WHERE nav_date='2026-12-11'`).Scan(&nStrike); err != nil {
		t.Fatal(err)
	}
	if nStrike != 1 {
		t.Fatalf("strike rows=%d want 1（幂等重写）", nStrike)
	}
}

func TestWriteStrikeRejectedNulls(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)

	a, err := Assemble(StrikeRequest{
		NavDate: nd, StrikeTS: nd, UnitsOutstanding: RatMust("100"),
		EnumerationBasis: EnumVenueDirect,
		Legs:             []InputLeg{storeLeg()},
		Missing:          []MissingLeg{{Venue: "xm", Asset: "USD", ScopeState: ScopeActive, Reason: "read_fail"}},
	})
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if err := WriteStrike(ctx, pool, StrikeRequest{
		NavDate: nd, StrikeTS: nd, UnitsOutstanding: RatMust("100"),
		EnumerationBasis: EnumVenueDirect,
		Legs:             []InputLeg{storeLeg()},
	}, a); err != nil {
		t.Fatalf("WriteStrike: %v", err)
	}
	got, err := GetStrike(ctx, pool, nd)
	if err != nil {
		t.Fatalf("GetStrike: %v", err)
	}
	if got == nil || got.State != StrikeRejectedIncomplete {
		t.Fatalf("state=%v want rejected_incomplete", got)
	}
	if got.TotalNetAssetsUSD != nil || got.NavPerUnit != nil {
		t.Fatal("rejected 落 value 列——半腿成账")
	}
	if len(got.MissingLegs) != 1 || got.MissingLegs[0].Venue != "xm" {
		t.Fatalf("missing_legs=%+v want xm 审计", got.MissingLegs)
	}
	// units 仍落（carry-forward 事实）
	if got.UnitsOutstanding == nil || got.UnitsOutstanding.Cmp(RatMust("100")) != 0 {
		t.Fatal("rejected units 未落")
	}
}

func TestWriteFlowIdempotent(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	preU, preN := RatMust("10000"), RatMust("11000")

	f := FlowRecord{
		FlowTS: nd.Add(6 * time.Hour), NavDate: nd,
		FlowType: FlowSubscription, AmountUSD: RatMust("550"),
		DedupeKey: "sub-test-1", EvidenceRef: "transit#1",
	}
	p, err := PriceFlow(preU, preN, f)
	if err != nil {
		t.Fatalf("PriceFlow: %v", err)
	}
	// 双写同 dedupe_key=幂等单行
	for i := 0; i < 2; i++ {
		if err := WriteFlow(ctx, pool, f, p); err != nil {
			t.Fatalf("WriteFlow %d: %v", i, err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_perf_nav_flow WHERE dedupe_key='sub-test-1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("flow rows=%d want 1（dedupe 幂等）", n)
	}
	// 读回 npu_used=1.1 精确
	var npu string
	if err := pool.QueryRow(ctx,
		`SELECT nav_per_unit_used::text FROM fin_perf_nav_flow WHERE dedupe_key='sub-test-1'`).Scan(&npu); err != nil {
		t.Fatal(err)
	}
	if npu != "1.100000000000000000" {
		t.Fatalf("npu_used=%s want 1.1", npu)
	}
}

func TestWriteAttributionUpsert(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

	a := AssembleAttribution(nd, AttributionInput{
		WealthPnL: RatMust("10"), PriceEffect: RatMust("4"),
		OwnerIntervention: RatMust("1"),
	})
	if err := WriteAttribution(ctx, pool, a); err != nil {
		t.Fatalf("WriteAttribution: %v", err)
	}
	// 重算覆盖不双行
	a2 := AssembleAttribution(nd, AttributionInput{WealthPnL: RatMust("12")})
	if err := WriteAttribution(ctx, pool, a2); err != nil {
		t.Fatalf("WriteAttribution2: %v", err)
	}
	var n int
	var res string
	if err := pool.QueryRow(ctx,
		`SELECT count(*), max(unattributed_residual)::text
		 FROM fin_perf_nav_attribution WHERE nav_date='2026-12-14'`).
		Scan(&n, &res); err != nil {
		t.Fatal(err)
	}
	if n != 1 || res != "12.000000000000000000" {
		t.Fatalf("attr rows=%d residual=%s want 1/12", n, res)
	}
}

// TestEpochSeedPresent 验收④前置：迁移 epoch 种子在册——
// units=12354.28890000 / nav_per_unit=1.00000000 / state=shadow。
func TestEpochSeedPresent(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	got, err := GetStrike(ctx, pool, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetStrike epoch: %v", err)
	}
	if got == nil {
		t.Fatal("epoch strike 未播种")
	}
	if got.State != StrikeShadow {
		t.Fatalf("epoch state=%s want shadow（待正式确认）", got.State)
	}
	if got.UnitsOutstanding == nil ||
		got.UnitsOutstanding.Cmp(RatMust("12354.2889")) != 0 {
		t.Fatalf("epoch units=%v want 12354.2889", RatDecimal(got.UnitsOutstanding, 8))
	}
	if got.NavPerUnit == nil || got.NavPerUnit.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("epoch npu=%v want 1.00000000", got.NavPerUnit)
	}
	if got.TotalNetAssetsUSD == nil ||
		got.TotalNetAssetsUSD.Cmp(RatMust("12354.2889")) != 0 {
		t.Fatalf("epoch net=%v want 12354.2889", RatDecimal(got.TotalNetAssetsUSD, 8))
	}
	// epoch 初始资金流在册（subscription@1.0 份额发行留痕）
	var nf int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_perf_nav_flow
		 WHERE nav_date='2026-12-10' AND flow_type='subscription'`).Scan(&nf); err != nil {
		t.Fatal(err)
	}
	if nf != 1 {
		t.Fatalf("epoch flow rows=%d want 1", nf)
	}
}
