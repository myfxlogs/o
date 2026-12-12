package perfnav

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// store_write.go —— fin_perf_nav_{baseline,flow,attribution} 写径
// （O-99995/O-100003 从 store.go 拆件过行闸棘轮）：append-only/
// 幂等语义见各函数头注。

// WriteBaseline 基准本金落账——append-only（ON CONFLICT DO NOTHING
// 幂等重放；无 UPDATE 径——shadow→official/重述=插新行，CTO 裁定）。
func WriteBaseline(ctx context.Context, pool *pgxpool.Pool, b BaselineRecord) error {
	nd := b.NavDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	_, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_baseline
		(baseline_id, nav_date, kind, status, capital_base_usd,
		 units_outstanding, nav_per_unit, restates_baseline_id, evidence)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (baseline_id) DO NOTHING`,
		b.BaselineID, nd, string(b.Kind), string(b.Status),
		numStr(b.CapitalBaseUSD), numStr(b.UnitsOutstanding),
		numStr(b.NavPerUnit), b.RestatesBaselineID, b.EvidenceRef)
	if err != nil {
		return fmt.Errorf("perfnav: baseline %s: %w", b.BaselineID, err)
	}
	return nil
}

// WriteFlow 资金流落账——dedupe_key 幂等（CTO 裁定：NOT NULL
// 非空稳定唯一——空/空白键 fail-closed 显式拒，防同
// subscription/redemption 重放双发份额；UNIQUE 冲突 DO NOTHING
// =同键重放不双计）。
func WriteFlow(ctx context.Context, pool *pgxpool.Pool, f FlowRecord, p *PricedFlow) error {
	if strings.TrimSpace(f.DedupeKey) == "" {
		return fmt.Errorf("perfnav: flow dedupe_key 空/空白——资金流必须稳定唯一键防重放双发（flow_type=%s）",
			f.FlowType)
	}
	nd := f.NavDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	_, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_flow
		(flow_ts, nav_date, flow_type, amount_usd, units_delta,
		 pre_flow_nav_per_unit, nav_per_unit_used, dedupe_key, evidence_ref)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (dedupe_key) DO NOTHING`,
		f.FlowTS, nd, string(f.FlowType),
		numStr(p.AmountUSD), numStr(p.UnitsDelta),
		numStr(p.PreFlowNavPerUnit), numStr(p.NavPerUnitUsed),
		f.DedupeKey, f.EvidenceRef)
	if err != nil {
		return fmt.Errorf("perfnav: flow: %w", err)
	}
	return nil
}

// WriteAttribution 归因八段 UPSERT（(nav_date,dim_type,dim_key)
// 复合键——重算覆盖不双行；维度行互不覆写 CTO 四轮③）。
func WriteAttribution(ctx context.Context, pool *pgxpool.Pool, a *Attribution) error {
	nd := a.NavDate.UTC().Truncate(24 * time.Hour).Format("2006-01-02")
	_, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_attribution
		(nav_date, dim_type, dim_key, wealth_pnl, price_effect_estimate,
		 quantity_flow_effect, realized_income, fees, funding,
		 unattributed_residual, owner_intervention, scope_transfer)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (nav_date, dim_type, dim_key) DO UPDATE SET
		 wealth_pnl=EXCLUDED.wealth_pnl,
		 price_effect_estimate=EXCLUDED.price_effect_estimate,
		 quantity_flow_effect=EXCLUDED.quantity_flow_effect,
		 realized_income=EXCLUDED.realized_income, fees=EXCLUDED.fees,
		 funding=EXCLUDED.funding,
		 unattributed_residual=EXCLUDED.unattributed_residual,
		 owner_intervention=EXCLUDED.owner_intervention,
		 scope_transfer=EXCLUDED.scope_transfer`,
		nd, string(a.DimType), a.DimKey, numStr(a.WealthPnL),
		numStr(a.PriceEffect), numStr(a.QuantityFlowEffect),
		numStr(a.RealizedIncome), numStr(a.Fees), numStr(a.Funding),
		numStr(a.UnattributedResidual), numStr(a.OwnerIntervention),
		numStr(a.ScopeTransfer))
	if err != nil {
		return fmt.Errorf("perfnav: attribution: %w", err)
	}
	return nil
}

// earReconJSON EarnRecon→jsonb 参数——nil→NULL；big.Rat 经
// encoding.TextMarshaler 落 "a/b" 规范串可回读。
func earReconJSON(r *EarnEpochRecon) any {
	if r == nil {
		return nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return nil // 不可序列化=不落证据面（字段均为值类型实际不可达）
	}
	return b
}
