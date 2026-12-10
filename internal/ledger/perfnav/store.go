package perfnav

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// store.go —— fin_perf_nav_* 权威面落账（O-99995）。写径幂等：
// strike/input 按 nav_date 重写（DELETE+INSERT 同事务——重试/
// 补 strike 不双行）+态机守卫（CTO 裁定②：同 hash 幂等重放原样
// 不动；official 后 shadow/rejected 禁覆写、official 重述须
// RestrikeEvidence——事务内先判态再写+schema 触发器双层
// fail-closed）；flow 按 dedupe_key 幂等（NOT NULL 非空稳定
// 唯一——空键 WriteFlow 显式拒，防重放双发份额）；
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

// capitalClassStr CapitalClass→列值——空=deployable 缺省（DB CHECK
// 闭集三值，空串会违例——归一在写径）。
func capitalClassStr(c CapitalClass) string {
	if c == "" {
		return string(CapDeployable)
	}
	return string(c)
}

// scopeDeployableStr bool→快照串——hash 面三态无必要（bool 二值
// 足够；scope 资格解析失败由 collector 显式置 false 落账）。
func scopeDeployableStr(b bool) string {
	if b {
		return "t"
	}
	return "f"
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
	accruedItemsJSON, err := json.Marshal(a.UnresolvedAccruedItems)
	if err != nil {
		return err
	}
	phantomJSON, err := json.Marshal(a.PhantomWriteoffs)
	if err != nil {
		return err
	}
	// ── strike 态机闸（CTO 裁定② fail-closed——事务内先判存量态
	// 再写；schema 触发器兜底双层）：
	//   · 同 nav_date 已有行且 input_snapshot_hash 相同=幂等重放
	//     →原样不动（strike+input 均不写）；
	//   · 旧态=official：新态≠official 恒拒（shadow/rejected 禁
	//     覆写 official——strike+input 原样不动）；新态=official
	//     须 RestrikeEvidence 显式锚（重述证据）；
	//   · 旧态非 official：shadow/rejected→任意态放行（正常推进）。
	var oldState, oldHash string
	err = tx.QueryRow(ctx,
		`SELECT state, input_snapshot_hash FROM fin_perf_nav_strike
		 WHERE nav_date=$1 FOR UPDATE`, nd).Scan(&oldState, &oldHash)
	if err != nil && err != pgx.ErrNoRows {
		return fmt.Errorf("perfnav: strike state check: %w", err)
	}
	if err == nil {
		if oldHash == a.InputSnapshotHash {
			return nil // 幂等重放——输入快照未变原样不动
		}
		if oldState == string(StrikeOfficial) {
			if a.State != StrikeOfficial {
				return fmt.Errorf("perfnav: strike %s 已 official 禁覆写为 %s",
					nd, a.State)
			}
			if req.RestrikeEvidence == "" {
				return fmt.Errorf("perfnav: strike %s official 重述须 restrike_evidence 显式锚",
					nd)
			}
		}
	}
	// official strike 引用核验（CTO 裁定——baseline 与 flow 分模型；
	// official 不得引用 shadow baseline：声明面之外 DB 实核，
	// caller 谎报 status 也写不进）。
	if string(a.State) == string(StrikeOfficial) {
		var st string
		err := tx.QueryRow(ctx,
			`SELECT status FROM fin_perf_nav_baseline WHERE baseline_id=$1`,
			req.BaselineID).Scan(&st)
		if err != nil {
			return fmt.Errorf("perfnav: official baseline %q 不在册: %w",
				req.BaselineID, err)
		}
		if st != string(BaselineOfficial) {
			return fmt.Errorf("perfnav: official strike 引用非 official baseline %q status=%s",
				req.BaselineID, st)
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO fin_perf_nav_strike
		(nav_date, strike_ts, scope_version, enumeration_basis, baseline_id,
		 total_assets_usd, total_liabilities_usd, total_net_assets_usd,
		 units_outstanding, nav_per_unit, state, valuation_confidence,
		 unresolved_items, risk_adjusted_equity_usd, deployed_capital_usd,
		 owner_total_assets_usd, managed_deployable_capital_usd,
		 unresolved_valuation_usd, unresolved_accrued_income_usd,
		 unresolved_accrued_items, phantom_writeoffs,
		 missing_legs, input_snapshot_hash, restrike_evidence)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
		ON CONFLICT (nav_date) DO UPDATE SET
		 strike_ts=EXCLUDED.strike_ts, scope_version=EXCLUDED.scope_version,
		 enumeration_basis=EXCLUDED.enumeration_basis,
		 baseline_id=EXCLUDED.baseline_id,
		 total_assets_usd=EXCLUDED.total_assets_usd,
		 total_liabilities_usd=EXCLUDED.total_liabilities_usd,
		 total_net_assets_usd=EXCLUDED.total_net_assets_usd,
		 units_outstanding=EXCLUDED.units_outstanding,
		 nav_per_unit=EXCLUDED.nav_per_unit, state=EXCLUDED.state,
		 valuation_confidence=EXCLUDED.valuation_confidence,
		 unresolved_items=EXCLUDED.unresolved_items,
		 risk_adjusted_equity_usd=EXCLUDED.risk_adjusted_equity_usd,
		 deployed_capital_usd=EXCLUDED.deployed_capital_usd,
		 owner_total_assets_usd=EXCLUDED.owner_total_assets_usd,
		 managed_deployable_capital_usd=EXCLUDED.managed_deployable_capital_usd,
		 unresolved_valuation_usd=EXCLUDED.unresolved_valuation_usd,
		 unresolved_accrued_income_usd=EXCLUDED.unresolved_accrued_income_usd,
		 unresolved_accrued_items=EXCLUDED.unresolved_accrued_items,
		 phantom_writeoffs=EXCLUDED.phantom_writeoffs,
		 missing_legs=EXCLUDED.missing_legs,
		 input_snapshot_hash=EXCLUDED.input_snapshot_hash,
		 restrike_evidence=EXCLUDED.restrike_evidence`,
		nd, req.StrikeTS, req.ScopeVersion, string(req.EnumerationBasis),
		req.BaselineID,
		numStr(a.TotalAssetsUSD), numStr(a.TotalLiabUSD), numStr(a.TotalNetAssetsUSD),
		numStr(a.UnitsOutstanding), numStr(a.NavPerUnit), string(a.State),
		req.ValuationConf, unresJSON,
		numStr(req.RiskAdjEquityUSD), numStr(req.DeployedCapitalUSD),
		numStr(a.OwnerTotalAssetsUSD), numStr(a.ManagedDeployableCapitalUSD),
		numStr(a.UnresolvedValUSD), numStr(a.UnresolvedAccruedIncomeUSD),
		accruedItemsJSON, phantomJSON, missJSON, a.InputSnapshotHash,
		req.RestrikeEvidence)
	if err != nil {
		return fmt.Errorf("perfnav: strike upsert: %w", err)
	}

	// input 明细重写——全量腿留痕（net_counted=false=dedup 落选、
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
			 confidence, net_group, net_role, leg_key, net_counted,
			 capital_class, scope_deployable, price_source,
			 post_epoch_flow, recon_note, shadow_base_proven, earn_recon, evidence_ref)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27)`,
			nd, l.Venue, l.AccountID, l.Asset,
			numStr(l.AssetQty), numStr(l.LiabilityQty), numStr(l.PriceUSD),
			numStr(RatMul(l.AssetQty, l.PriceUSD)),
			numStr(RatMul(l.LiabilityQty, l.PriceUSD)),
			string(l.SourceType), srcTS, l.PreEpochExists,
			string(l.ScopeState),
			string(l.ValuationModel), string(l.Confidence),
			l.NetGroup, string(l.NetRole), l.LegKey, cl.Counted,
			capitalClassStr(l.CapitalClass), l.ScopeDeployable,
			l.PriceSource, l.PostEpochFlow, l.ReconNote, l.ShadowBaseProven,
			earReconJSON(l.EarnRecon), l.EvidenceRef); err != nil {
			return fmt.Errorf("perfnav: input %s/%s/%s: %w", l.Venue, l.AccountID, l.Asset, err)
		}
	}
	return tx.Commit(ctx)
}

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
		 unattributed_residual, owner_intervention)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (nav_date, dim_type, dim_key) DO UPDATE SET
		 wealth_pnl=EXCLUDED.wealth_pnl,
		 price_effect_estimate=EXCLUDED.price_effect_estimate,
		 quantity_flow_effect=EXCLUDED.quantity_flow_effect,
		 realized_income=EXCLUDED.realized_income, fees=EXCLUDED.fees,
		 funding=EXCLUDED.funding,
		 unattributed_residual=EXCLUDED.unattributed_residual,
		 owner_intervention=EXCLUDED.owner_intervention`,
		nd, string(a.DimType), a.DimKey, numStr(a.WealthPnL),
		numStr(a.PriceEffect), numStr(a.QuantityFlowEffect),
		numStr(a.RealizedIncome), numStr(a.Fees), numStr(a.Funding),
		numStr(a.UnattributedResidual), numStr(a.OwnerIntervention))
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
