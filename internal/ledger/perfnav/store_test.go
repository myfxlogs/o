package perfnav

import (
	"bytes"
	"context"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
)

// store_test.go —— 落账面验收（真 PG 共享 schema）：
//   strike/input/flow/attribution 写读回环 NUMERIC 精确；
//   rejected_incomplete value 列 NULL；epoch 种子行在册
//   （验收④生产回放前置——部署后产库实证由 Land 拍核）。

func storeLeg() InputLeg {
	return leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive)
}

// seedBaseline official 基准行——official strike 的闸⑥+WriteStrike
// DB 核验前置（baseline:test-official 与 req()/各夹具 BaselineID 对齐；
// ON CONFLICT 幂等，多测试共享池安全）。
func seedBaseline(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	err := WriteBaseline(context.Background(), pool, BaselineRecord{
		BaselineID: "baseline:test-official",
		NavDate:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Kind:       BaselineEpoch, Status: BaselineOfficial,
		CapitalBaseUSD:   RatMust("10000"),
		UnitsOutstanding: RatMust("10000"),
		NavPerUnit:       big.NewRat(1, 1),
		EvidenceRef:      "test-seed",
	})
	if err != nil {
		t.Fatalf("WriteBaseline: %v", err)
	}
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
	seedBaseline(t, pool)
	// O-100003 B3：official units 对账——写 +500 subscription 流
	// （nav_date∈(baseline 2026-01-01, strike 2026-12-11]），
	// units=baseline 10000+flow 500=10500——夹Tem具与台账语义
	// 一致而非绕过对账。
	flowF := FlowRecord{
		FlowTS: nd.Add(-24 * time.Hour), NavDate: nd.Add(-24 * time.Hour),
		FlowType: FlowSubscription, AmountUSD: RatMust("500"),
		DedupeKey: "sub-roundtrip-500", EvidenceRef: "test-flow#1",
	}
	flowP, err := PriceFlow(RatMust("10000"), RatMust("10000"), flowF)
	if err != nil {
		t.Fatalf("PriceFlow: %v", err)
	}
	if err := WriteFlow(ctx, pool, flowF, flowP); err != nil {
		t.Fatalf("WriteFlow: %v", err)
	}
	req := StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: legs, UnitsOutstanding: RatMust("10500"),
		DeployedCapitalUSD: RatMust("8000"),
	}
	a, err := Assemble(req)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if err := WriteStrike(ctx, pool, req, a); err != nil {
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
	// CTO 裁定③ counted 语义钉死——excluded 腿 net_counted=true
	// （dedup 标志）但 scope_state=excluded：最终计入须
	// net_counted∧scope_state='active'，消费者禁单凭
	// net_counted 误判（mixed-scope 回归锚）。
	var exCounted bool
	var exScope string
	if err := pool.QueryRow(ctx,
		`SELECT net_counted, scope_state FROM fin_perf_nav_input
		 WHERE nav_date='2026-12-11' AND asset='BTC'`).Scan(&exCounted, &exScope); err != nil {
		t.Fatalf("excluded 腿读回: %v", err)
	}
	if !exCounted || exScope != "excluded" {
		t.Fatalf("excluded 腿 net_counted=%v scope=%q——dedup 标志与 scope 态必须分列",
			exCounted, exScope)
	}

	// 幂等重写：同 nav_date 再写不双行（B5 装配绑定——req 必须与
	// assembly 同源，复用同一 req 全字段）
	if err := WriteStrike(ctx, pool, req, a); err != nil {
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

	req := StrikeRequest{
		NavDate: nd, StrikeTS: nd, UnitsOutstanding: RatMust("100"),
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs:    []InputLeg{storeLeg()},
		Missing: []MissingLeg{{Venue: "xm", Asset: "USD", ScopeState: ScopeActive, Reason: "read_fail"}},
	}
	a, err := Assemble(req)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if err := WriteStrike(ctx, pool, req, a); err != nil {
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

// TestWriteFlowDedupeKeyGate CTO 裁定（同轮必修——UNIQUE(NULL)
// 不冲突，同 subscription/redemption 重放可双发份额）：dedupe_key
// NOT NULL 非空稳定唯一——空/空白键 WriteFlow fail-closed 显式拒
// （三 flow_type 同闸——owner_adjust 特殊路不得留 NULL 后门）；
// schema 层 NOT NULL+CHECK 双保险（直插绕 Go 闸同拒）；同键重放
// 不双发由 TestWriteFlowIdempotent 在案。
func TestWriteFlowDedupeKeyGate(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	preU, preN := RatMust("10000"), RatMust("11000")

	flows := []FlowRecord{
		{FlowTS: nd.Add(6 * time.Hour), NavDate: nd, FlowType: FlowSubscription,
			AmountUSD: RatMust("10")},
		{FlowTS: nd.Add(7 * time.Hour), NavDate: nd, FlowType: FlowRedemption,
			UnitsDelta: RatMust("-1")},
		{FlowTS: nd.Add(8 * time.Hour), NavDate: nd, FlowType: FlowOwnerAdjust,
			AmountUSD: RatMust("10"), UnitsDelta: RatMust("0")},
	}
	for _, f := range flows {
		for _, dk := range []string{"", "   "} {
			f.DedupeKey = dk
			p, err := PriceFlow(preU, preN, f)
			if err != nil {
				t.Fatalf("PriceFlow %s: %v", f.FlowType, err)
			}
			if err := WriteFlow(ctx, pool, f, p); err == nil {
				t.Fatalf("WriteFlow %s dedupe_key=%q 应拒——空键防重放双发",
					f.FlowType, dk)
			}
		}
	}
	// schema 层：直插 NULL/空白绕 Go 闸同拒（NOT NULL+CHECK）
	for _, dk := range []string{"NULL", "''", "'   '"} {
		var n int
		err := pool.QueryRow(ctx, fmt.Sprintf(
			`INSERT INTO fin_perf_nav_flow
			 (flow_ts, nav_date, flow_type, amount_usd, units_delta,
			  pre_flow_nav_per_unit, nav_per_unit_used, dedupe_key)
			 VALUES (now(), '2026-12-15', 'subscription', 1, 1, 1, 1, %s)
			 RETURNING 1`, dk)).Scan(&n)
		if err == nil {
			t.Fatalf("直插 dedupe_key=%s 应被 schema 拒", dk)
		}
	}
}

func TestWriteAttributionUpsert(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

	a := AssembleAttribution(nd, AttrDimPortfolio, "", AttributionInput{
		WealthPnL: RatMust("10"), PriceEffect: RatMust("4"),
		OwnerIntervention: RatMust("1"),
	})
	if err := WriteAttribution(ctx, pool, a); err != nil {
		t.Fatalf("WriteAttribution: %v", err)
	}
	// 重算覆盖不双行
	a2 := AssembleAttribution(nd, AttrDimPortfolio, "", AttributionInput{WealthPnL: RatMust("12")})
	if err := WriteAttribution(ctx, pool, a2); err != nil {
		t.Fatalf("WriteAttribution2: %v", err)
	}
	// 维度行同 nav_date 共存不互覆（CTO 四轮③）——SATS 对冲组
	// net_group 聚合行独立落账
	sats := AssembleAttribution(nd, AttrDimNetGroup, "sats_hedge",
		AttributionInput{WealthPnL: RatMust("0.25")})
	if err := WriteAttribution(ctx, pool, sats); err != nil {
		t.Fatalf("WriteAttribution sats_hedge: %v", err)
	}
	// net_group 重算覆盖自身行不双行、portfolio 行不受影响
	sats2 := AssembleAttribution(nd, AttrDimNetGroup, "sats_hedge",
		AttributionInput{WealthPnL: RatMust("0.30")})
	if err := WriteAttribution(ctx, pool, sats2); err != nil {
		t.Fatalf("WriteAttribution sats_hedge2: %v", err)
	}
	var n int
	var res, hedgeRes string
	if err := pool.QueryRow(ctx,
		`SELECT count(*),
			max(unattributed_residual) FILTER (WHERE dim_type='portfolio')::text,
			max(unattributed_residual) FILTER (WHERE dim_type='net_group' AND dim_key='sats_hedge')::text
		 FROM fin_perf_nav_attribution WHERE nav_date='2026-12-14'`).
		Scan(&n, &res, &hedgeRes); err != nil {
		t.Fatal(err)
	}
	if n != 2 || res != "12.000000000000000000" ||
		hedgeRes != "0.300000000000000000" {
		t.Fatalf("attr rows=%d portfolio=%s sats_hedge=%s want 2/12/0.30",
			n, res, hedgeRes)
	}
	// schema CHECK：非 portfolio 维度空 dim_key 拒；非法 dim_type 拒
	bad := AssembleAttribution(nd, AttrDimNetGroup, "",
		AttributionInput{WealthPnL: RatMust("1")})
	if err := WriteAttribution(ctx, pool, bad); err == nil {
		t.Fatal("net_group 空 dim_key 应被 CHECK 拒")
	}
}

// TestWriteStrikePhantomAccrued COS#102094③+补证③——phantom 核销
// 声明与 Earn 应计未决额显式列落账（不置零不盲加），jsonb 审计
// 面+hash 敏感（声明变=输入快照变）。
func TestWriteStrikePhantomAccrued(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

	// COS#102123 定案锚——BTT 残差 320000=2025 withdrawal raw fee
	// 同额：FeeQty 同额+FeeBillRef 在案才成立（费用补簿修账非
	// 资产核销）。
	phantoms := []PhantomWriteoff{{
		Venue: "okx", AccountID: "funding", Asset: "BTT",
		LedgerClaim: RatMust("320000"), FeeQty: RatMust("320000"),
		FeeBillRef:  "fin_venue_bill#withdraw-2025-BTT",
		Reason:      "ledger_residual_eq_withdrawal_raw_fee_same_amount",
		EvidenceRef: "cos-102123",
	}}
	seedBaseline(t, pool)
	base := func() StrikeRequest {
		return StrikeRequest{
			NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
			EnumerationBasis: EnumVenueDirect,
			BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
			Legs:                       []InputLeg{storeLeg()},
			UnitsOutstanding:           RatMust("10000"),
			PhantomWriteoffs:           phantoms,
			UnresolvedAccruedIncomeUSD: RatMust("3.25"),
			UnresolvedAccruedItems:     []string{"okx/USDT/earn"},
		}
	}
	a, err := Assemble(base())
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.UnresolvedAccruedIncomeUSD == nil ||
		a.UnresolvedAccruedIncomeUSD.Cmp(RatMust("3.25")) != 0 {
		t.Fatalf("accrued passthrough=%v want 3.25", a.UnresolvedAccruedIncomeUSD)
	}
	if len(a.PhantomWriteoffs) != 1 || a.PhantomWriteoffs[0].Asset != "BTT" {
		t.Fatalf("phantom passthrough=%+v want BTT", a.PhantomWriteoffs)
	}
	// phantom 不入资产向量——net 不虚增
	if a.TotalNetAssetsUSD.Cmp(RatMust("10000")) != 0 {
		t.Fatalf("net=%s want 10000（phantom 不构成资本）",
			RatDecimal(a.TotalNetAssetsUSD, 8))
	}
	if err := WriteStrike(ctx, pool, base(), a); err != nil {
		t.Fatalf("WriteStrike: %v", err)
	}
	got, err := GetStrike(ctx, pool, nd)
	if err != nil {
		t.Fatalf("GetStrike: %v", err)
	}
	if got == nil {
		t.Fatal("strike 未落账")
	}
	if got.UnresolvedAccruedIncomeUSD == nil ||
		got.UnresolvedAccruedIncomeUSD.Cmp(RatMust("3.25")) != 0 {
		t.Fatalf("accrued=%v want 3.25", got.UnresolvedAccruedIncomeUSD)
	}
	if len(got.UnresolvedAccruedItems) != 1 ||
		got.UnresolvedAccruedItems[0] != "okx/USDT/earn" {
		t.Fatalf("accrued_items=%+v", got.UnresolvedAccruedItems)
	}
	if len(got.PhantomWriteoffs) != 1 ||
		got.PhantomWriteoffs[0].Asset != "BTT" ||
		got.PhantomWriteoffs[0].LedgerClaim.Cmp(RatMust("320000")) != 0 ||
		got.PhantomWriteoffs[0].FeeQty == nil ||
		got.PhantomWriteoffs[0].FeeQty.Cmp(RatMust("320000")) != 0 ||
		got.PhantomWriteoffs[0].FeeBillRef == "" {
		t.Fatalf("phantom_writeoffs=%+v want BTT/320000 fee 同额+bill 锚",
			got.PhantomWriteoffs)
	}
	// hash 敏感锚：phantom 声明变→snapshot_hash 变
	a2, err := Assemble(func() StrikeRequest {
		r := base()
		r.PhantomWriteoffs = nil
		return r
	}())
	if err != nil {
		t.Fatalf("Assemble2: %v", err)
	}
	if a.InputSnapshotHash == a2.InputSnapshotHash {
		t.Fatal("phantom 声明变 hash 不变——声明面漏入快照")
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
	// CTO 裁定（baseline/flow 分模型）：epoch 基准=baseline 行非
	// flow——strike 显式引用 baseline_id，flow 表 epoch 日零订阅
	// 种子（12354.2889@1.0 非真实资金流，post-epoch 才进 flow）。
	if got.BaselineID != "epoch:2026-12-10" {
		t.Fatalf("epoch strike baseline_id=%q want epoch:2026-12-10", got.BaselineID)
	}
	// CTO 裁定①：seed strike enumeration_basis=真值 owner_directive
	// ——shadow 向量非 venue/account/asset 全量直读枚举，假标
	// venue_direct=假证据（回归：seed 不得冒充 official 枚举基）。
	if got.EnumerationBasis != string(EnumOwnerDirective) {
		t.Fatalf("epoch enumeration_basis=%q want owner_directive（非 venue_direct 假证据）",
			got.EnumerationBasis)
	}
	bl, err := GetBaseline(ctx, pool, "epoch:2026-12-10")
	if err != nil {
		t.Fatalf("GetBaseline epoch: %v", err)
	}
	if bl == nil {
		t.Fatal("epoch baseline 未播种")
	}
	if bl.Kind != BaselineEpoch || bl.Status != BaselineShadow {
		t.Fatalf("epoch baseline kind=%s status=%s want epoch/shadow",
			bl.Kind, bl.Status)
	}
	if bl.CapitalBaseUSD == nil ||
		bl.CapitalBaseUSD.Cmp(RatMust("12354.2889")) != 0 {
		t.Fatalf("epoch capital_base=%v want 12354.2889",
			RatDecimal(bl.CapitalBaseUSD, 8))
	}
	if bl.UnitsOutstanding == nil ||
		bl.UnitsOutstanding.Cmp(RatMust("12354.28890000")) != 0 {
		t.Fatalf("epoch units=%v want 12354.28890000",
			RatDecimal(bl.UnitsOutstanding, 8))
	}
	if bl.NavPerUnit == nil || bl.NavPerUnit.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("epoch npu=%v want 1.00000000", bl.NavPerUnit)
	}
	// flow 种子已删——epoch 日 subscription 行=0（重放不双发行）
	var nf int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_perf_nav_flow
		 WHERE nav_date='2026-12-10' AND flow_type='subscription'`).Scan(&nf); err != nil {
		t.Fatal(err)
	}
	if nf != 0 {
		t.Fatalf("epoch flow rows=%d want 0（baseline 非 flow——CTO 裁定）", nf)
	}
}

// TestBaselineAppendOnly CTO 裁定回归——baseline append-only：
// shadow 不得 UPDATE 成 official（同 id 重写=冲突丢弃状态不变），
// shadow→official/重述=插新行，LatestOfficial=最新 official 行；
// migration 重放/部分重跑不重复发行（ON CONFLICT 幂等）。
func TestBaselineAppendOnly(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	// 案a：同 id shadow→"official" 重写被拒——状态仍 shadow 单行
	shadow := BaselineRecord{
		BaselineID: "baseline:append-test", NavDate: epochTS.AddDate(0, 0, 1),
		Kind: BaselineEpoch, Status: BaselineShadow,
		CapitalBaseUSD: RatMust("5000"), UnitsOutstanding: RatMust("5000"),
		NavPerUnit: big.NewRat(1, 1), EvidenceRef: "v1",
	}
	if err := WriteBaseline(ctx, pool, shadow); err != nil {
		t.Fatalf("WriteBaseline shadow: %v", err)
	}
	promote := shadow
	promote.Status = BaselineOfficial // 伪升级——append-only 拒改
	if err := WriteBaseline(ctx, pool, promote); err != nil {
		t.Fatalf("WriteBaseline promote: %v", err)
	}
	got, err := GetBaseline(ctx, pool, "baseline:append-test")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != BaselineShadow {
		t.Fatalf("status=%s want shadow（UPDATE 径不存在——伪升级丢弃）",
			got.Status)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_perf_nav_baseline
		 WHERE baseline_id='baseline:append-test'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("baseline rows=%d want 1（重放不重复发行）", n)
	}

	// 案b：正式确认=插新 official 行（restates 链回 shadow）
	official := BaselineRecord{
		BaselineID: "baseline:append-test-v2", NavDate: shadow.NavDate,
		Kind: BaselineEpoch, Status: BaselineOfficial,
		CapitalBaseUSD: RatMust("5000"), UnitsOutstanding: RatMust("5000"),
		NavPerUnit:         big.NewRat(1, 1),
		RestatesBaselineID: "baseline:append-test", EvidenceRef: "confirm-v2",
	}
	if err := WriteBaseline(ctx, pool, official); err != nil {
		t.Fatalf("WriteBaseline official: %v", err)
	}
	latest, err := LatestOfficialBaseline(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if latest == nil || latest.BaselineID != "baseline:append-test-v2" {
		t.Fatalf("latest official=%v want append-test-v2（最新 official 行=当前基准）",
			latest)
	}
	if latest.RestatesBaselineID != "baseline:append-test" {
		t.Fatalf("restates=%q want 链回 shadow", latest.RestatesBaselineID)
	}
}

// TestWriteStrikeDCDLegKey CTO 裁定回归（PG 层非纯 Assemble）——
// 同 venue/account/asset/source_type 三张 USDT DCD component
// （450×3）+aggregate（1350）仅靠 leg_key 区分：不违唯一键、
// 留痕行数=4、counted 标记正确（aggregate 计/component 落选
// 留痕）、二次写幂等不双行。
func TestWriteStrikeDCDLegKey(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)

	dcdLeg := func(role NetRole, key, qty string) InputLeg {
		l := leg("okx", "dcd", "USDT", qty, "0", "1", ScopeActive)
		l.NetGroup = "dcd-call-450x3"
		l.NetRole = role
		l.LegKey = key
		return l
	}
	legs := []InputLeg{
		dcdLeg(NetComponent, "position_ref:111", "450"),
		dcdLeg(NetComponent, "position_ref:222", "450"),
		dcdLeg(NetComponent, "position_ref:333", "450"),
		dcdLeg(NetAggregate, "product_id:dcd-agg", "1350"),
	}
	seedBaseline(t, pool)
	req := StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: legs, UnitsOutstanding: RatMust("10000"), // B3 对账=baseline.units+Σflow(无流)=10000
	}
	a, err := Assemble(req)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("state=%s want official", a.State)
	}
	// 去重验收：aggregate 计 1350，component×3 落选不计——net=1350
	if a.TotalNetAssetsUSD.Cmp(RatMust("1350")) != 0 {
		t.Fatalf("net=%s want 1350（DCD 去重不双计）",
			RatDecimal(a.TotalNetAssetsUSD, 8))
	}
	// 首写+二次写（幂等重写路径——DELETE+INSERT 不撞唯一键）
	for i := 0; i < 2; i++ {
		if err := WriteStrike(ctx, pool, req, a); err != nil {
			t.Fatalf("WriteStrike %d: %v", i, err)
		}
	}
	var nRows, nCounted, nComp int
	if err := pool.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE net_counted),
		count(*) FILTER (WHERE net_role='component' AND NOT net_counted)
		FROM fin_perf_nav_input WHERE nav_date='2026-12-16'`).
		Scan(&nRows, &nCounted, &nComp); err != nil {
		t.Fatal(err)
	}
	if nRows != 4 || nCounted != 1 || nComp != 3 {
		t.Fatalf("input rows=%d net_counted=%d comp_notcounted=%d want 4/1/3",
			nRows, nCounted, nComp)
	}
	// leg_key 留痕可读回区分
	var keys int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT leg_key)
		FROM fin_perf_nav_input WHERE nav_date='2026-12-16'`).Scan(&keys); err != nil {
		t.Fatal(err)
	}
	if keys != 4 {
		t.Fatalf("distinct leg_key=%d want 4（唯一键成员实证）", keys)
	}
}

// TestWriteInputEarnRecon CN-014 落账锚——EarnRecon 证据经
// input.earn_recon jsonb 持久化（逐腿可审计，非仅内存面）。
func TestWriteInputEarnRecon(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

	// FIX2：official recon 须 Asset+EpochTS=StrikeTS+成对绑定——
	// 本测试验 earn_recon jsonb 落账，手工构造 proven recon 绑
	// nd（accrued=0→应计腿不强制，单本金腿即合法对）。
	recon := &EarnEpochRecon{
		Asset:              "DOGE",
		EpochTS:            nd,
		InventoryQty:       RatMust("295.40620018"),
		EpochPrincipalQty:  RatMust("295.40612570"),
		EpochAccruedQty:    new(big.Rat),
		PrincipalQtyProven: true,
		EvidenceRef:        "forensics-doge",
	}
	earnLeg := leg("okx", "earn", "DOGE",
		RatDecimal(recon.EpochPrincipalQty, 18), "0", "0.04936", ScopeActive)
	earnLeg.SourceType = SrcVenueAPI
	earnLeg.LegKey = "earn_principal:doge"
	earnLeg.EarnRecon = recon
	earnLeg.CapitalClass = CapResidualNondeploy

	seedBaseline(t, pool)
	req := StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: []InputLeg{earnLeg}, UnitsOutstanding: RatMust("10000"), // B3 对账=baseline.units(无流)
	}
	a, err := Assemble(req)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("state=%s want official", a.State)
	}
	if err := WriteStrike(ctx, pool, req, a); err != nil {
		t.Fatalf("WriteStrike: %v", err)
	}
	var raw []byte
	if err := pool.QueryRow(ctx,
		`SELECT earn_recon FROM fin_perf_nav_input
		 WHERE nav_date='2026-12-17' AND asset='DOGE'`).Scan(&raw); err != nil {
		t.Fatalf("earn_recon read: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("earn_recon 未落账")
	}
	// big.Rat 经 TextMarshaler 落 "a/b" 精确分数形（SetString 可回读）
	if !bytes.Contains(raw, []byte("EpochPrincipalQty")) ||
		!bytes.Contains(raw, []byte("forensics-doge")) {
		t.Fatalf("earn_recon 内容异常: %s", raw)
	}
}

// TestWriteStrikeStateMachine CTO 裁定②——official 后禁覆写
// （schema 触发器+writepath 双层 fail-closed）：
//
//	· official→shadow/rejected 恒拒且 strike+input 原样不动；
//	· official→official 异 hash 须 RestrikeEvidence 显式锚；
//	· 同 hash=幂等重放原样不动；
//	· 非 official→任意态放行（正常推进）。
func TestWriteStrikeStateMachine(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	seedBaseline(t, pool)

	mkReq := func(legs []InputLeg) StrikeRequest {
		return StrikeRequest{
			NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
			EnumerationBasis: EnumVenueDirect,
			BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
			Legs: legs, UnitsOutstanding: RatMust("10000"),
		}
	}
	legs1 := []InputLeg{storeLeg()}
	a1, err := Assemble(mkReq(legs1))
	if err != nil {
		t.Fatalf("Assemble1: %v", err)
	}
	if err := WriteStrike(ctx, pool, mkReq(legs1), a1); err != nil {
		t.Fatalf("WriteStrike official 首写: %v", err)
	}
	countInputs := func() int {
		var n int
		if err := pool.QueryRow(ctx,
			`SELECT count(*) FROM fin_perf_nav_input WHERE nav_date=$1`,
			"2026-12-18").Scan(&n); err != nil {
			t.Fatalf("input count: %v", err)
		}
		return n
	}
	if n := countInputs(); n != 1 {
		t.Fatalf("input rows=%d want 1", n)
	}

	// ① 同 hash 幂等重放→原样不动（不触发态机闸）
	if err := WriteStrike(ctx, pool, mkReq(legs1), a1); err != nil {
		t.Fatalf("幂等重放应过: %v", err)
	}

	// ② official→shadow 拒——strike+input 原样不动
	shadowReq := mkReq(legs1)
	shadowReq.Intraday = true
	shadowA, err := Assemble(shadowReq)
	if err != nil {
		t.Fatalf("Assemble shadow: %v", err)
	}
	if shadowA.State != StrikeShadow {
		t.Fatalf("shadow state=%s", shadowA.State)
	}
	if err := WriteStrike(ctx, pool, shadowReq, shadowA); err == nil {
		t.Fatal("official→shadow 应拒")
	}
	got, _ := GetStrike(ctx, pool, nd)
	if got.State != StrikeOfficial || got.TotalNetAssetsUSD.Cmp(RatMust("10000")) != 0 {
		t.Fatalf("覆写后 state=%s net=%v——official 被污染", got.State, got.TotalNetAssetsUSD)
	}
	if got.RestrikeEvidence != "" {
		t.Fatalf("幂等重放不应写 restrike_evidence=%q", got.RestrikeEvidence)
	}
	if n := countInputs(); n != 1 {
		t.Fatalf("拒写后 input rows=%d want 1（原样不动）", n)
	}

	// ③ official→rejected 拒
	rejReq := mkReq(legs1)
	rejReq.Missing = []MissingLeg{{Venue: "xm", Asset: "USD",
		ScopeState: ScopeActive, Reason: "read_fail"}}
	rejA, err := Assemble(rejReq)
	if err != nil {
		t.Fatalf("Assemble rej: %v", err)
	}
	if err := WriteStrike(ctx, pool, rejReq, rejA); err == nil {
		t.Fatal("official→rejected 应拒")
	}
	got, _ = GetStrike(ctx, pool, nd)
	if got.State != StrikeOfficial {
		t.Fatalf("rejected 覆写后 state=%s", got.State)
	}

	// ④ official→official 异 hash 无 restrike_evidence 拒
	legs2 := []InputLeg{storeLeg(), leg("xm", "110660304", "USD", "500", "0", "1", ScopeActive)}
	a2, err := Assemble(mkReq(legs2))
	if err != nil {
		t.Fatalf("Assemble2: %v", err)
	}
	if a2.InputSnapshotHash == a1.InputSnapshotHash {
		t.Fatal("异腿集 hash 应变")
	}
	if err := WriteStrike(ctx, pool, mkReq(legs2), a2); err == nil {
		t.Fatal("official 重述无 evidence 应拒")
	}
	got, _ = GetStrike(ctx, pool, nd)
	if got.TotalNetAssetsUSD.Cmp(RatMust("10000")) != 0 {
		t.Fatalf("拒写后 net=%v want 10000（原样不动）",
			RatDecimal(got.TotalNetAssetsUSD, 8))
	}

	// ⑤ schema 触发器兜底——绕过 writepath 直 UPDATE 同拒
	if _, err := pool.Exec(ctx,
		`UPDATE fin_perf_nav_strike SET state='shadow' WHERE nav_date='2026-12-18'`); err == nil {
		t.Fatal("触发器应拒 official→shadow 直 UPDATE")
	}
	if _, err := pool.Exec(ctx,
		`UPDATE fin_perf_nav_strike SET nav_per_unit=9 WHERE nav_date='2026-12-18'`); err == nil {
		t.Fatal("触发器应拒 official→official 无 restrike_evidence 直 UPDATE")
	}

	// ⑥ official→official 异 hash 带 RestrikeEvidence→放行留痕
	restrikeReq := mkReq(legs2)
	restrikeReq.RestrikeEvidence = "ops_event#102400-restatement-anchor"
	if err := WriteStrike(ctx, pool, restrikeReq, a2); err != nil {
		t.Fatalf("带 evidence 重述应过: %v", err)
	}
	got, err = GetStrike(ctx, pool, nd)
	if err != nil {
		t.Fatalf("GetStrike: %v", err)
	}
	if got.State != StrikeOfficial ||
		got.TotalNetAssetsUSD.Cmp(RatMust("10500")) != 0 {
		t.Fatalf("重述后 state=%s net=%v want official/10500",
			got.State, RatDecimal(got.TotalNetAssetsUSD, 8))
	}
	if got.RestrikeEvidence != "ops_event#102400-restatement-anchor" {
		t.Fatalf("restrike_evidence=%q 未留痕", got.RestrikeEvidence)
	}
	if n := countInputs(); n != 2 {
		t.Fatalf("重述后 input rows=%d want 2", n)
	}

	// ⑦ 非 official→任意态放行（shadow→official 正常推进）
	nd2 := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	shadowReq2 := StrikeRequest{
		NavDate: nd2, StrikeTS: nd2, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: legs1, UnitsOutstanding: RatMust("10000"), Intraday: true,
	}
	shadowA2, err := Assemble(shadowReq2)
	if err != nil {
		t.Fatalf("Assemble shadow2: %v", err)
	}
	if err := WriteStrike(ctx, pool, shadowReq2, shadowA2); err != nil {
		t.Fatalf("shadow 首写: %v", err)
	}
	officialReq2 := mkReq(legs1)
	officialReq2.NavDate = nd2
	officialReq2.StrikeTS = nd2
	a3, err := Assemble(officialReq2)
	if err != nil {
		t.Fatalf("Assemble3: %v", err)
	}
	if err := WriteStrike(ctx, pool, officialReq2, a3); err != nil {
		t.Fatalf("shadow→official 推进应过: %v", err)
	}
	got2, _ := GetStrike(ctx, pool, nd2)
	if got2.State != StrikeOfficial {
		t.Fatalf("nd2 state=%s want official", got2.State)
	}
}

// TestSchemaAppendOnlyGuards A2（CTO ADDENDUM 裁定）库层闸回归——
// baseline/flow/strike append-only 触发器（UPDATE/DELETE 一律拒）
// +TRUNCATE 语句级闸、restatement 链/official evidence CHECK、
// strike official 禁 DELETE（shadow/rejected 可删——未确认态清理合法）。
func TestSchemaAppendOnlyGuards(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	// 案a：baseline UPDATE/DELETE 直拒（append-only——状态推进
	// =插新行非改写；migration epoch 种子行在册作靶）
	if _, err := pool.Exec(ctx,
		`UPDATE fin_perf_nav_baseline SET status='official'
		 WHERE baseline_id='epoch:2026-12-10'`); err == nil {
		t.Fatal("baseline UPDATE 应被 append-only 触发器拒")
	}
	if _, err := pool.Exec(ctx,
		`DELETE FROM fin_perf_nav_baseline
		 WHERE baseline_id='epoch:2026-12-10'`); err == nil {
		t.Fatal("baseline DELETE 应被 append-only 触发器拒")
	}

	// 案a2：TRUNCATE 语句级闸（CTO 预审——TRUNCATE 不触发行级
	// 触发器，append-only 必须独立 BEFORE TRUNCATE 语句级闸）
	if _, err := pool.Exec(ctx, `TRUNCATE fin_perf_nav_baseline`); err == nil {
		t.Fatal("baseline TRUNCATE 应被语句级触发器拒")
	}
	if _, err := pool.Exec(ctx, `TRUNCATE fin_perf_nav_flow`); err == nil {
		t.Fatal("flow TRUNCATE 应被语句级触发器拒")
	}
	// 八轮 FIX2③：strike TRUNCATE 同律闸（official 账 append-only）
	if _, err := pool.Exec(ctx, `TRUNCATE fin_perf_nav_strike`); err == nil {
		t.Fatal("strike TRUNCATE 应被语句级触发器拒")
	}
	// 挂载断言：pg_trigger 在册（tgtype bit5=TRUNCATE，32）
	var nTrg int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_trigger
		WHERE tgrelid IN ('fin_perf_nav_baseline'::regclass,
			'fin_perf_nav_flow'::regclass,
			'fin_perf_nav_strike'::regclass)
		  AND NOT tgisinternal AND (tgtype::int & 32) <> 0`).Scan(&nTrg); err != nil {
		t.Fatalf("trigger catalog: %v", err)
	}
	if nTrg != 3 {
		t.Fatalf("BEFORE TRUNCATE 触发器挂载=%d want 3", nTrg)
	}

	// 案b：restatement 链 CHECK——kind=restatement 无回指=孤儿拒
	if _, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_baseline
		(baseline_id, nav_date, kind, status, capital_base_usd,
		 units_outstanding, nav_per_unit, evidence)
		VALUES ('baseline:a2-chain-test','2026-12-11','restatement',
		 'shadow',1,1,1,'ev')`); err == nil {
		t.Fatal("restatement 无 restates_baseline_id 应 CHECK 拒")
	}
	// 案c：official baseline 空 evidence=无证据锚拒
	if _, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_baseline
		(baseline_id, nav_date, kind, status, capital_base_usd,
		 units_outstanding, nav_per_unit, evidence)
		VALUES ('baseline:a2-ev-test','2026-12-11','epoch',
		 'official',1,1,1,'')`); err == nil {
		t.Fatal("official baseline 空 evidence 应 CHECK 拒")
	}
	// 对照：restatement 带回指+evidence=放行
	if _, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_baseline
		(baseline_id, nav_date, kind, status, capital_base_usd,
		 units_outstanding, nav_per_unit, restates_baseline_id, evidence)
		VALUES ('baseline:a2-chain-ok','2026-12-11','restatement',
		 'shadow',1,1,1,'epoch:2026-12-10','ev')`); err != nil {
		t.Fatalf("restatement 带链应过: %v", err)
	}

	// 案d：flow UPDATE/DELETE 直拒（历史流永久留痕）——nav_date
	// 取 baseline.nav_date 当日（O-100003 B3 生效窗 (baseline,
	// strike] 之外——不污染本测试案e official strike 的 units
	// 对账，append-only 闸验收与 recon 语义解耦）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_flow
		(flow_ts, nav_date, flow_type, amount_usd, units_delta,
		 pre_flow_nav_per_unit, nav_per_unit_used, dedupe_key)
		VALUES ('2026-01-01 01:00+00','2026-01-01','subscription',
		 100,100,1,1,'a2-guard-flow-1')`); err != nil {
		t.Fatalf("flow seed: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE fin_perf_nav_flow SET amount_usd=0
		 WHERE dedupe_key='a2-guard-flow-1'`); err == nil {
		t.Fatal("flow UPDATE 应被 append-only 触发器拒")
	}
	if _, err := pool.Exec(ctx,
		`DELETE FROM fin_perf_nav_flow
		 WHERE dedupe_key='a2-guard-flow-1'`); err == nil {
		t.Fatal("flow DELETE 应被 append-only 触发器拒")
	}

	// 案e：strike official 禁 DELETE / shadow 可删
	nd := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	seedBaseline(t, pool)
	req := StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: []InputLeg{storeLeg()}, UnitsOutstanding: RatMust("10000"),
	}
	a, err := Assemble(req)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("state=%s want official", a.State)
	}
	if err := WriteStrike(ctx, pool, req, a); err != nil {
		t.Fatalf("WriteStrike: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`DELETE FROM fin_perf_nav_strike WHERE nav_date='2026-12-20'`); err == nil {
		t.Fatal("official strike DELETE 应被触发器拒")
	}
	// shadow 行可删（未确认态清理合法）
	if _, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_strike
		(nav_date, strike_ts, units_outstanding, state)
		VALUES ('2026-12-21','2026-12-21 00:00+00',1,'shadow')`); err != nil {
		t.Fatalf("shadow strike seed: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`DELETE FROM fin_perf_nav_strike WHERE nav_date='2026-12-21'`); err != nil {
		t.Fatalf("shadow strike DELETE 应放行: %v", err)
	}
}

// TestWriteStrikeUnitsRecon O-100003 B3——official strike 事务内
// units 对账：units_outstanding == baseline.units + Σ生效
// flow.units_delta（生效窗 flow.nav_date ∈ (baseline.nav_date,
// strike.nav_date]）。不等=拒写；窗界外流不计。
func TestWriteStrikeUnitsRecon(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	seedBaseline(t, pool) // units=10000 @nav_date=2026-01-01

	mkFlow := func(key, navDate string, unitsDelta string) {
		f := FlowRecord{
			FlowTS: mustTime(navDate + "T06:00:00Z"), NavDate: mustTime(navDate + "T00:00:00Z"),
			FlowType: FlowSubscription, AmountUSD: RatMust(unitsDelta),
			DedupeKey: key, EvidenceRef: "recon-test",
		}
		p, err := PriceFlow(RatMust("10000"), RatMust("10000"), f)
		if err != nil {
			t.Fatalf("PriceFlow %s: %v", key, err)
		}
		if err := WriteFlow(ctx, pool, f, p); err != nil {
			t.Fatalf("WriteFlow %s: %v", key, err)
		}
	}
	mkStrike := func(nd time.Time, units string) StrikeRequest {
		return StrikeRequest{
			NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
			EnumerationBasis: EnumVenueDirect,
			BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
			Legs: []InputLeg{storeLeg()}, UnitsOutstanding: RatMust(units),
		}
	}

	// 案a0：窗内流 +300（nav_date=2026-12-21 ∈ (01-01, strike]）——
	// 先落负例再落正例（同 nav_date official 后异 hash 重写须
	// restrike_evidence，会先撞态机闸而非对账闸——负例须用
	// 未占用 nav_date）。
	mkFlow("recon-sub-300", "2026-12-21", "300")
	ndB := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	reqB := mkStrike(ndB, "10299") // want=10300，少计 1
	aB, err := Assemble(reqB)
	if err != nil {
		t.Fatalf("Assemble B: %v", err)
	}
	if err := WriteStrike(ctx, pool, reqB, aB); err == nil {
		t.Fatal("units≠baseline+Σflow 应拒")
	} else if !bytes.Contains([]byte(err.Error()), []byte("units 对账失败")) {
		t.Fatalf("拒因非 units 对账: %v", err)
	}

	// 案a：同窗 units=10300=10000+300 放行
	ndA := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	reqA := mkStrike(ndA, "10300")
	aA, err := Assemble(reqA)
	if err != nil {
		t.Fatalf("Assemble A: %v", err)
	}
	if err := WriteStrike(ctx, pool, reqA, aA); err != nil {
		t.Fatalf("units 对账一致应过: %v", err)
	}

	// 案c：strike 日当日流计入（nav_date=strike 日≤上界）——
	// ndC=12-23 再 +200 流（nav_date=12-23）→ units=10500
	mkFlow("recon-sub-200", "2026-12-23", "200")
	ndC := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	reqC := mkStrike(ndC, "10500")
	aC, err := Assemble(reqC)
	if err != nil {
		t.Fatalf("Assemble C: %v", err)
	}
	if err := WriteStrike(ctx, pool, reqC, aC); err != nil {
		t.Fatalf("当日流计入应过: %v", err)
	}

	// 案d：baseline.nav_date 当日流不计（窗 (baseline, strike]
	// 左开）——nav_date=2026-01-01=baseline 日 +999 流，
	// ndD=12-24 units 仍=10500（窗内流累计）放行
	mkFlowRaw(t, pool, "recon-sub-excluded", "2026-01-01", "999")
	ndD := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	reqD := mkStrike(ndD, "10500")
	aD, err := Assemble(reqD)
	if err != nil {
		t.Fatalf("Assemble D: %v", err)
	}
	if err := WriteStrike(ctx, pool, reqD, aD); err != nil {
		t.Fatalf("baseline 日流不计应过: %v", err)
	}
}

// mkFlowRaw 裸 SQL 流种子——units_delta 与 amount 解耦（对账
// 只核 units_delta；subscription 语义由 WriteFlow 径管）。
func mkFlowRaw(t *testing.T, pool *pgxpool.Pool, key, navDate, unitsDelta string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO fin_perf_nav_flow
		(flow_ts, nav_date, flow_type, amount_usd, units_delta,
		 pre_flow_nav_per_unit, nav_per_unit_used, dedupe_key, evidence_ref)
		VALUES ($1::timestamptz,$2::date,'subscription',$3::numeric,$3::numeric,1,1,$4,'recon-raw')`,
		navDate+" 06:00+00", navDate, unitsDelta, key); err != nil {
		t.Fatalf("flow raw %s: %v", key, err)
	}
}

// TestWriteStrikeAssemblyBinding O-100003 B5①——WriteStrike 须核
// a 由 req 现装配：手改/陈旧 assembly=拒（fail-closed）。
func TestWriteStrikeAssemblyBinding(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	seedBaseline(t, pool)

	req := StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: []InputLeg{storeLeg()}, UnitsOutstanding: RatMust("10000"),
	}
	a, err := Assemble(req)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	// 手改 assembly——NavPerUnit 篡改（真 assembly 不可能产出）
	tampered := *a
	tampered.NavPerUnit = RatMust("9.99")
	if err := WriteStrike(ctx, pool, req, &tampered); err == nil {
		t.Fatal("手改 assembly 应拒")
	} else if !bytes.Contains([]byte(err.Error()), []byte("assembly 与 req 不符")) {
		t.Fatalf("拒因非装配绑定: %v", err)
	}
	// 陈旧 assembly——同 nav_date 不同 req 装配（units 变更）
	staleReq := req
	staleReq.UnitsOutstanding = RatMust("10001")
	staleA, err := Assemble(staleReq)
	if err != nil {
		t.Fatalf("Assemble stale: %v", err)
	}
	if err := WriteStrike(ctx, pool, req, staleA); err == nil {
		t.Fatal("req↔assembly 错配应拒")
	}
	// 对照：req+a 同源=放行
	if err := WriteStrike(ctx, pool, req, a); err != nil {
		t.Fatalf("同源 assembly 应过: %v", err)
	}
}

// TestInputMutationGuard O-100003 B5②——fin_perf_nav_input 裸
// UPDATE/DELETE/TRUNCATE 被 schema 触发器拒（写径 GUC 放行）；
// INSERT append 面不闸（证据追加不改写）。
func TestInputMutationGuard(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	nd := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	seedBaseline(t, pool)

	req := StrikeRequest{
		NavDate: nd, StrikeTS: nd, ScopeVersion: "v1",
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: []InputLeg{storeLeg()}, UnitsOutstanding: RatMust("10000"),
	}
	a, err := Assemble(req)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if err := WriteStrike(ctx, pool, req, a); err != nil {
		t.Fatalf("WriteStrike: %v", err)
	}
	// 裸 UPDATE/DELETE/TRUNCATE 全拒
	for _, sql := range []string{
		`UPDATE fin_perf_nav_input SET price_usd=0 WHERE nav_date='2026-12-26'`,
		`DELETE FROM fin_perf_nav_input WHERE nav_date='2026-12-26'`,
		`TRUNCATE fin_perf_nav_input`,
	} {
		if _, err := pool.Exec(ctx, sql); err == nil {
			t.Fatalf("裸 input 改写应拒: %s", sql)
		}
	}
	// 行仍在（拒写未污染）
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_perf_nav_input WHERE nav_date='2026-12-26'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("input rows=%d want 1（拒写原样不动）", n)
	}
}
