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

// store_read.go —— fin_perf_nav_* 读回面（O-99995）：StrikeRow/
// GetStrike/numRat——NUMERIC→big.Rat 精确回环（pgtype.Numeric
// Int×10^Exp；float 永不入径）。与 store.go 写径分件过行闸。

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

// GetStrike strike 读回——测试/消费面锚（NUMERIC→Rat 回环）。
type StrikeRow struct {
	NavDate                     time.Time
	State                       StrikeState
	EnumerationBasis            string
	BaselineID                  string // 引用基准本金版本键（CTO 裁定——official 不引 shadow）
	TotalAssetsUSD              *big.Rat
	TotalLiabUSD                *big.Rat
	TotalNetAssetsUSD           *big.Rat
	UnitsOutstanding            *big.Rat
	NavPerUnit                  *big.Rat
	OwnerTotalAssetsUSD         *big.Rat
	ManagedDeployableCapitalUSD *big.Rat
	UnresolvedValUSD            *big.Rat
	// UnresolvedAccruedIncomeUSD/COS#102094①——Earn 应计重建失败
	// 额；UnresolvedAccruedItems/PhantomWriteoffs jsonb 审计面。
	UnresolvedAccruedIncomeUSD *big.Rat
	UnresolvedAccruedItems     []string
	PhantomWriteoffs           []PhantomWriteoff
	MissingLegs                []MissingLeg
	InputSnapshotHash          string
	// RestrikeEvidence official→official 重述证据锚（CTO 裁定②——
	// 空=首次写/非重述；非空=重述行留痕）。
	RestrikeEvidence string
}

func GetStrike(ctx context.Context, pool *pgxpool.Pool, navDate time.Time) (*StrikeRow, error) {
	nd := navDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	var r StrikeRow
	var state, basis, bl string
	var ta, tl, tn, un, npu, ot, md, uv, uai any
	var missJSON, accItemsJSON, phantomJSON []byte
	var hash, restrike string
	err := pool.QueryRow(ctx, `SELECT nav_date, state, enumeration_basis, baseline_id,
		total_assets_usd, total_liabilities_usd, total_net_assets_usd,
		units_outstanding, nav_per_unit, owner_total_assets_usd,
		managed_deployable_capital_usd, unresolved_valuation_usd,
		unresolved_accrued_income_usd, unresolved_accrued_items,
		phantom_writeoffs, missing_legs, input_snapshot_hash,
		restrike_evidence
		FROM fin_perf_nav_strike WHERE nav_date=$1`, nd).Scan(
		&r.NavDate, &state, &basis, &bl, &ta, &tl, &tn, &un, &npu, &ot, &md, &uv,
		&uai, &accItemsJSON, &phantomJSON, &missJSON, &hash, &restrike)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.State = StrikeState(state)
	r.EnumerationBasis = basis
	r.BaselineID = bl
	r.InputSnapshotHash = hash
	r.RestrikeEvidence = restrike
	for dst, src := range map[**big.Rat]any{
		&r.TotalAssetsUSD: ta, &r.TotalLiabUSD: tl, &r.TotalNetAssetsUSD: tn,
		&r.UnitsOutstanding: un, &r.NavPerUnit: npu,
		&r.OwnerTotalAssetsUSD: ot, &r.ManagedDeployableCapitalUSD: md,
		&r.UnresolvedValUSD: uv, &r.UnresolvedAccruedIncomeUSD: uai,
	} {
		v, err := numRat(src)
		if err != nil {
			return nil, err
		}
		*dst = v
	}
	if len(accItemsJSON) > 0 {
		if err := json.Unmarshal(accItemsJSON, &r.UnresolvedAccruedItems); err != nil {
			return nil, err
		}
	}
	if len(phantomJSON) > 0 {
		if err := json.Unmarshal(phantomJSON, &r.PhantomWriteoffs); err != nil {
			return nil, err
		}
	}
	if len(missJSON) > 0 {
		if err := json.Unmarshal(missJSON, &r.MissingLegs); err != nil {
			return nil, err
		}
	}
	return &r, nil
}

// BaselineRow 基准本金读回行（append-only 面——GetBaseline 按键、
// LatestOfficialBaseline=当前 official=最新 official 行）。
type BaselineRow struct {
	BaselineRecord
	CreatedAt time.Time
}

func scanBaseline(row pgx.Row) (*BaselineRow, error) {
	var b BaselineRow
	var kind, status string
	var nd time.Time
	var cb, un, npu any
	err := row.Scan(&b.BaselineID, &nd, &kind, &status,
		&cb, &un, &npu, &b.RestatesBaselineID, &b.EvidenceRef, &b.CreatedAt)
	if err != nil {
		return nil, err
	}
	b.NavDate = nd
	b.Kind = BaselineKind(kind)
	b.Status = BaselineStatus(status)
	for dst, src := range map[**big.Rat]any{
		&b.CapitalBaseUSD: cb, &b.UnitsOutstanding: un, &b.NavPerUnit: npu,
	} {
		v, err := numRat(src)
		if err != nil {
			return nil, err
		}
		*dst = v
	}
	return &b, nil
}

// GetBaseline 按 baseline_id 读回——nil=不在册。
func GetBaseline(ctx context.Context, pool *pgxpool.Pool, baselineID string) (*BaselineRow, error) {
	b, err := scanBaseline(pool.QueryRow(ctx,
		`SELECT baseline_id, nav_date, kind, status, capital_base_usd,
		 units_outstanding, nav_per_unit, restates_baseline_id,
		 evidence, created_at FROM fin_perf_nav_baseline
		 WHERE baseline_id=$1`, baselineID))
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}

// verifyOfficialBasis official strike 写前核验（O-99995 CTO 裁定
// +O-100003 B3）——baseline 实核+units 对账，非 official 态直通：
//
//	· baseline_id 必须在册且 status=official（official 不得引
//	  shadow——caller 谎报 status 也写不进）；
//	· units_outstanding == baseline.units_outstanding + Σ生效
//	  flow.units_delta 事务内对账，不等=拒（份额台账断裂=错 NAV）。
//
// 生效流机读定义：flow.nav_date ∈ (baseline.nav_date,
// strike.nav_date]——baseline.units 是其 nav_date 当日 strike 的
// 期初份额，nav_date≤baseline 日的流已含在基准内（或属基准日
// 自身 strike 语义）不得重复计；strike 日当日流计入当日 units
// （ApplyFlowUnits 序贯语义一致）。nd=归一化 nav_date 串。
func verifyOfficialBasis(ctx context.Context, tx pgx.Tx, req StrikeRequest,
	a *StrikeAssembly, nd string) error {
	if a.State != StrikeOfficial {
		return nil
	}
	var st string
	var bNavDate time.Time
	var bUnits any
	err := tx.QueryRow(ctx,
		`SELECT status, nav_date, units_outstanding
		 FROM fin_perf_nav_baseline WHERE baseline_id=$1`,
		req.BaselineID).Scan(&st, &bNavDate, &bUnits)
	if err != nil {
		return fmt.Errorf("perfnav: official baseline %q 不在册: %w",
			req.BaselineID, err)
	}
	if st != string(BaselineOfficial) {
		return fmt.Errorf("perfnav: official strike 引用非 official baseline %q status=%s",
			req.BaselineID, st)
	}
	// Σ生效 flow.units_delta——NUMERIC 求和精确，text 出参
	// ParseRat 回环（float 永不入径）。
	var flowSum string
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(units_delta),0)::text
		 FROM fin_perf_nav_flow
		 WHERE nav_date > $1::date AND nav_date <= $2::date`,
		bNavDate.Format("2006-01-02"), nd).Scan(&flowSum)
	if err != nil {
		return fmt.Errorf("perfnav: units recon flow sum: %w", err)
	}
	bUnitsR, err := numRat(bUnits)
	if err != nil {
		return fmt.Errorf("perfnav: units recon baseline units: %w", err)
	}
	flowR, err := numRat(flowSum)
	if err != nil {
		return fmt.Errorf("perfnav: units recon flow units: %w", err)
	}
	want := new(big.Rat).Add(bUnitsR, flowR)
	got := RatOrNil(a.UnitsOutstanding)
	diff := new(big.Rat).Sub(got, want)
	if new(big.Rat).Abs(diff).Cmp(unitsReconTol) > 0 {
		return fmt.Errorf("perfnav: units 对账失败 nav_date=%s baseline=%s units=%s want=%s（baseline.units+Σ生效flow）",
			nd, req.BaselineID, got.FloatString(8), want.FloatString(8))
	}
	return nil
}

// LatestOfficialBaseline 当前 official 基准=最新 official 行
// （created_at DESC——append-only 序即版本序；nil=尚无 official）。
func LatestOfficialBaseline(ctx context.Context, pool *pgxpool.Pool) (*BaselineRow, error) {
	return scanBaseline(pool.QueryRow(ctx,
		`SELECT baseline_id, nav_date, kind, status, capital_base_usd,
		 units_outstanding, nav_per_unit, restates_baseline_id,
		 evidence, created_at FROM fin_perf_nav_baseline
		 WHERE status='official' ORDER BY created_at DESC LIMIT 1`))
}
