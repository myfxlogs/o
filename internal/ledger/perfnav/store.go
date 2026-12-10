package perfnav

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/big"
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

// unitsReconTol official strike units 对账容差=1e-8 份额
// （O-100003 B3）——NUMERIC(38,18) 落账舍入上界远小于此；
// 份额量级~1e4 时 1e-8≈USD 1e-4，只兜截断误差不兜真断裂。
var unitsReconTol = RatMust("0.00000001")

// numStr *big.Rat→NUMERIC 文本（nil→nil——显式缺列）。
func numStr(r *big.Rat) *string {
	if r == nil {
		return nil
	}
	s := RatDecimal(r, ratScale)
	return &s
}

// numStrZero NOT NULL 数量列写径——nil 语义=0（无负债腿
// LiabilityQty=nil≠NULL 列违例；asset/liability qty 列
// schema NOT NULL DEFAULT 0，写径显式落 0 不留 NULL）。
func numStrZero(r *big.Rat) *string {
	if r == nil {
		return numStr(big.NewRat(0, 1))
	}
	return numStr(r)
}

// capitalClassStr CapitalClass→列值——空=deployable 缺省（DB CHECK
// 闭集三值，空串会违例——归一在写径）。
func capitalClassStr(c CapitalClass) string {
	if c == "" {
		return string(CapDeployable)
	}
	return string(c)
}

// netRoleStr NetRole→列值——空=standalone 缺省（DB CHECK 闭集
// 三值同 capitalClassStr 律——collector 腿零值不炸 CHECK）。
func netRoleStr(r NetRole) string {
	if r == "" {
		return string(NetStandalone)
	}
	return string(r)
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
// O-100003 写径三闸：
//
//	B5① assembly 绑定——a 必须由 req 现装配（重算全等比对，
//	  手改/陈旧 assembly=拒）；
//	B5② input 防改写——fin_perf_nav_input DELETE/INSERT 走
//	  GUC perfnav.input_write 放行，裸 SQL 改删被 schema
//	  触发器拒（fin_0395）；
//	B3  units 对账——official 时事务内核
//	  units_outstanding == baseline.units + Σ生效 flow.units_delta
//	  （生效=flow.nav_date ∈ (baseline.nav_date, strike.nav_date]），
//	  不等=拒（份额台账与 strike 断裂=错 NAV）。
func WriteStrike(ctx context.Context, pool *pgxpool.Pool, req StrikeRequest, a *StrikeAssembly) error {
	// B5① assembly 绑定（纯函数核验先于一切写——fail-fast）。
	want, err := Assemble(req)
	if err != nil {
		return fmt.Errorf("perfnav: WriteStrike req 装配失败: %w", err)
	}
	wa, err := json.Marshal(want)
	if err != nil {
		return fmt.Errorf("perfnav: WriteStrike want 序列化: %w", err)
	}
	aa, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("perfnav: WriteStrike got 序列化: %w", err)
	}
	if !bytes.Equal(wa, aa) {
		return fmt.Errorf("perfnav: WriteStrike assembly 与 req 不符——a 必须由 req 装配（禁手改/陈旧 assembly）")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// B5② input 写径 GUC——schema 触发器认此放行本事务 DELETE+INSERT。
	if _, err := tx.Exec(ctx,
		`SELECT set_config('perfnav.input_write','on',true)`); err != nil {
		return fmt.Errorf("perfnav: input_write GUC: %w", err)
	}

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
	// official strike 引用核验+units 对账（O-99995 CTO 裁定+
	// O-100003 B3——实现面 store_read.go verifyOfficialBasis）。
	if err := verifyOfficialBasis(ctx, tx, req, a, nd); err != nil {
		return err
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
			numStrZero(l.AssetQty), numStrZero(l.LiabilityQty), numStr(l.PriceUSD),
			numStr(RatMul(l.AssetQty, l.PriceUSD)),
			numStr(RatMul(l.LiabilityQty, l.PriceUSD)),
			string(l.SourceType), srcTS, l.PreEpochExists,
			string(l.ScopeState),
			string(l.ValuationModel), string(l.Confidence),
			l.NetGroup, netRoleStr(l.NetRole), l.LegKey, cl.Counted,
			capitalClassStr(l.CapitalClass), l.ScopeDeployable,
			l.PriceSource, l.PostEpochFlow, l.ReconNote, l.ShadowBaseProven,
			earReconJSON(l.EarnRecon), l.EvidenceRef); err != nil {
			return fmt.Errorf("perfnav: input %s/%s/%s: %w", l.Venue, l.AccountID, l.Asset, err)
		}
	}
	return tx.Commit(ctx)
}
