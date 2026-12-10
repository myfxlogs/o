package perfnav

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// store.go —— fin_perf_nav_* 权威面落账（O-99995）。写径幂等：
// strike/input 按 nav_date 重写（DELETE+INSERT 同事务——重试/
// 补 strike 不双行）；flow 按 dedupe_key 幂等（NULL 不撞唯一）；
// attribution 按 nav_date UPSERT。numeric(38,18) 经 RatDecimal
// 定点串入、string 读出 ParseRat 回环——float 永不入权威径。

const ratScale = 18

// numStr *big.Rat→NUMERIC 文本（nil→nil——显式缺列）。
func numStr(r *big.Rat) *string {
	if r == nil {
		return nil
	}
	s := RatDecimal(r, ratScale)
	return &s
}

// numRat NUMERIC→*big.Rat（NULL→nil）。pgx any 扫描面 NUMERIC 落
// pgtype.Numeric（Int×10^Exp 精确有理）——text 形（::text 投影/外源
// 串）走 ParseRat；float64 永不入径。
func numRat(v any) (*big.Rat, error) {
	if v == nil {
		return nil, nil
	}
	switch n := v.(type) {
	case string:
		return ParseRat(n)
	case pgtype.Numeric:
		if !n.Valid {
			return nil, nil
		}
		if n.NaN || n.InfinityModifier != pgtype.Finite || n.Int == nil {
			return nil, fmt.Errorf("perfnav: numeric 非有限值 %v", n)
		}
		r := new(big.Rat).SetInt(n.Int)
		e := int64(n.Exp)
		if e >= 0 {
			return r.Mul(r, pow10Rat(e)), nil
		}
		return r.Quo(r, pow10Rat(-e)), nil
	}
	return nil, fmt.Errorf("perfnav: numeric 非 string/Numeric 型 %T", v)
}

func pow10Rat(e int64) *big.Rat {
	return new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(e), nil))
}

// capitalClassStr CapitalClass→列值——空=deployable 缺省（DB CHECK
// 闭集三值，空串会违例——归一在写径）。
func capitalClassStr(c CapitalClass) string {
	if c == "" {
		return string(CapDeployable)
	}
	return string(c)
}

// WriteStrike strike+input 明细同事务落账——rejected_incomplete 时
// value 列全 NULL（半腿不静默成账），missing_legs jsonb 审计。
func WriteStrike(ctx context.Context, pool *pgxpool.Pool, req StrikeRequest, a *StrikeAssembly) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	nd := req.NavDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	missJSON, err := json.Marshal(a.MissingLegs)
	if err != nil {
		return err
	}
	unresJSON, err := json.Marshal(a.UnresolvedItems)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO fin_perf_nav_strike
		(nav_date, strike_ts, scope_version, enumeration_basis,
		 total_assets_usd, total_liabilities_usd, total_net_assets_usd,
		 units_outstanding, nav_per_unit, state, valuation_confidence,
		 unresolved_items, risk_adjusted_equity_usd, deployed_capital_usd,
		 owner_total_capital_base_usd, managed_deployable_capital_base_usd,
		 unresolved_valuation_usd, missing_legs, input_snapshot_hash)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		ON CONFLICT (nav_date) DO UPDATE SET
		 strike_ts=EXCLUDED.strike_ts, scope_version=EXCLUDED.scope_version,
		 enumeration_basis=EXCLUDED.enumeration_basis,
		 total_assets_usd=EXCLUDED.total_assets_usd,
		 total_liabilities_usd=EXCLUDED.total_liabilities_usd,
		 total_net_assets_usd=EXCLUDED.total_net_assets_usd,
		 units_outstanding=EXCLUDED.units_outstanding,
		 nav_per_unit=EXCLUDED.nav_per_unit, state=EXCLUDED.state,
		 valuation_confidence=EXCLUDED.valuation_confidence,
		 unresolved_items=EXCLUDED.unresolved_items,
		 risk_adjusted_equity_usd=EXCLUDED.risk_adjusted_equity_usd,
		 deployed_capital_usd=EXCLUDED.deployed_capital_usd,
		 owner_total_capital_base_usd=EXCLUDED.owner_total_capital_base_usd,
		 managed_deployable_capital_base_usd=EXCLUDED.managed_deployable_capital_base_usd,
		 unresolved_valuation_usd=EXCLUDED.unresolved_valuation_usd,
		 missing_legs=EXCLUDED.missing_legs,
		 input_snapshot_hash=EXCLUDED.input_snapshot_hash`,
		nd, req.StrikeTS, req.ScopeVersion, string(req.EnumerationBasis),
		numStr(a.TotalAssetsUSD), numStr(a.TotalLiabUSD), numStr(a.TotalNetAssetsUSD),
		numStr(a.UnitsOutstanding), numStr(a.NavPerUnit), string(a.State),
		req.ValuationConf, unresJSON,
		numStr(req.RiskAdjEquityUSD), numStr(req.DeployedCapitalUSD),
		numStr(a.OwnerTotalCapitalUSD), numStr(a.ManagedDeployableUSD),
		numStr(a.UnresolvedValUSD), missJSON, a.InputSnapshotHash)
	if err != nil {
		return fmt.Errorf("perfnav: strike upsert: %w", err)
	}

	// input 明细重写——全量腿留痕（counted=false=dedup 落选、
	// scope≠active=列示不计入；scope_state 列自带四态可见性）。
	if _, err := tx.Exec(ctx,
		`DELETE FROM fin_perf_nav_input WHERE nav_date=$1`, nd); err != nil {
		return fmt.Errorf("perfnav: input purge: %w", err)
	}
	for _, cl := range a.Counted {
		l := cl.Leg
		// source_ts 零值=未声明→NULL（非 '0001-01-01' 伪时点）
		var srcTS *time.Time
		if !l.SourceTS.IsZero() {
			t := l.SourceTS
			srcTS = &t
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fin_perf_nav_input
			(nav_date, venue, account_id, asset, asset_qty, liability_qty,
			 price_usd, asset_value_usd, liability_value_usd, source_type,
			 source_ts, pre_epoch_exists, scope_state, valuation_model,
			 confidence, net_group, net_role, counted, capital_class,
			 evidence_ref)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
			nd, l.Venue, l.AccountID, l.Asset,
			numStr(l.AssetQty), numStr(l.LiabilityQty), numStr(l.PriceUSD),
			numStr(RatMul(l.AssetQty, l.PriceUSD)),
			numStr(RatMul(l.LiabilityQty, l.PriceUSD)),
			string(l.SourceType), srcTS, l.PreEpochExists,
			string(l.ScopeState),
			string(l.ValuationModel), string(l.Confidence),
			l.NetGroup, string(l.NetRole), cl.Counted,
			capitalClassStr(l.CapitalClass), l.EvidenceRef); err != nil {
			return fmt.Errorf("perfnav: input %s/%s/%s: %w", l.Venue, l.AccountID, l.Asset, err)
		}
	}
	return tx.Commit(ctx)
}

// WriteFlow 资金流落账——dedupe_key 幂等（NULL 不撞唯一=不幂等流
// 允许多行）。
func WriteFlow(ctx context.Context, pool *pgxpool.Pool, f FlowRecord, p *PricedFlow) error {
	nd := f.NavDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	var dk *string
	if f.DedupeKey != "" {
		dk = &f.DedupeKey
	}
	_, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_flow
		(flow_ts, nav_date, flow_type, amount_usd, units_delta,
		 pre_flow_nav_per_unit, nav_per_unit_used, dedupe_key, evidence_ref)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (dedupe_key) DO NOTHING`,
		f.FlowTS, nd, string(f.FlowType),
		numStr(p.AmountUSD), numStr(p.UnitsDelta),
		numStr(p.PreFlowNavPerUnit), numStr(p.NavPerUnitUsed),
		dk, f.EvidenceRef)
	if err != nil {
		return fmt.Errorf("perfnav: flow: %w", err)
	}
	return nil
}

// WriteAttribution 归因八段 UPSERT（nav_date PK——重算覆盖不双行）。
func WriteAttribution(ctx context.Context, pool *pgxpool.Pool, a *Attribution) error {
	nd := a.NavDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	_, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_attribution
		(nav_date, wealth_pnl, price_effect_estimate, quantity_flow_effect,
		 realized_income, fees, funding, unattributed_residual,
		 owner_intervention)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (nav_date) DO UPDATE SET
		 wealth_pnl=EXCLUDED.wealth_pnl,
		 price_effect_estimate=EXCLUDED.price_effect_estimate,
		 quantity_flow_effect=EXCLUDED.quantity_flow_effect,
		 realized_income=EXCLUDED.realized_income, fees=EXCLUDED.fees,
		 funding=EXCLUDED.funding,
		 unattributed_residual=EXCLUDED.unattributed_residual,
		 owner_intervention=EXCLUDED.owner_intervention`,
		nd, numStr(a.WealthPnL), numStr(a.PriceEffect),
		numStr(a.QuantityFlowEffect), numStr(a.RealizedIncome),
		numStr(a.Fees), numStr(a.Funding), numStr(a.UnattributedResidual),
		numStr(a.OwnerIntervention))
	if err != nil {
		return fmt.Errorf("perfnav: attribution: %w", err)
	}
	return nil
}

// GetStrike strike 读回——测试/消费面锚（NUMERIC→Rat 回环）。
type StrikeRow struct {
	NavDate              time.Time
	State                StrikeState
	EnumerationBasis     string
	TotalAssetsUSD       *big.Rat
	TotalLiabUSD         *big.Rat
	TotalNetAssetsUSD    *big.Rat
	UnitsOutstanding     *big.Rat
	NavPerUnit           *big.Rat
	OwnerTotalCapitalUSD *big.Rat
	ManagedDeployableUSD *big.Rat
	UnresolvedValUSD     *big.Rat
	MissingLegs          []MissingLeg
	InputSnapshotHash    string
}

func GetStrike(ctx context.Context, pool *pgxpool.Pool, navDate time.Time) (*StrikeRow, error) {
	nd := navDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	var r StrikeRow
	var state, basis string
	var ta, tl, tn, un, npu, ot, md, uv any
	var missJSON []byte
	var hash string
	err := pool.QueryRow(ctx, `SELECT nav_date, state, enumeration_basis,
		total_assets_usd, total_liabilities_usd, total_net_assets_usd,
		units_outstanding, nav_per_unit, owner_total_capital_base_usd,
		managed_deployable_capital_base_usd, unresolved_valuation_usd,
		missing_legs, input_snapshot_hash
		FROM fin_perf_nav_strike WHERE nav_date=$1`, nd).Scan(
		&r.NavDate, &state, &basis, &ta, &tl, &tn, &un, &npu, &ot, &md, &uv,
		&missJSON, &hash)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.State = StrikeState(state)
	r.EnumerationBasis = basis
	r.InputSnapshotHash = hash
	for dst, src := range map[**big.Rat]any{
		&r.TotalAssetsUSD: ta, &r.TotalLiabUSD: tl, &r.TotalNetAssetsUSD: tn,
		&r.UnitsOutstanding: un, &r.NavPerUnit: npu,
		&r.OwnerTotalCapitalUSD: ot, &r.ManagedDeployableUSD: md,
		&r.UnresolvedValUSD: uv,
	} {
		v, err := numRat(src)
		if err != nil {
			return nil, err
		}
		*dst = v
	}
	if len(missJSON) > 0 {
		if err := json.Unmarshal(missJSON, &r.MissingLegs); err != nil {
			return nil, err
		}
	}
	return &r, nil
}
