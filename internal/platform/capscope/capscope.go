// Package capscope —— fin_capital_scope canonical SSOT 读件（O-99980）。
// 资本范围唯一机读权威：lifecycle_state/capital_role/decision_role/
// include_in_* 钉死每 scope 资本语义；fin_account/fin_venue_roster
// 降 operational metadata——NAV/业绩/对账/risk 各面统一经本包消费，
// 禁止各写一套范围判断（spec 根修方向②）。
package capscope

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// IncludeKind 计入面谓词选择子（对应 include_in_* 三列）。
type IncludeKind int

const (
	IncludeNAV IncludeKind = iota
	IncludePerformance
	// IncludeDeployableCapital scope 级资本资格谓词（CTO 2026-12-10
	// 接口裁定）——true=本 scope 可进可部署资本评估候选集；逐资产
	// 可部署性须再与 O-99995 asset 级 capital_class 相交，消费面
	// 不得把本谓词 true 直接解释为全资产 deployable。
	IncludeDeployableCapital
)

// Scope 单行资本范围裁定。
type Scope struct {
	ScopeID      string
	Venue        string
	AccountID    string
	Login        string
	Lifecycle    string // active|retired|excluded|pending
	CapitalRole  string // o_capital|owner_operated|legacy|pending_decision
	DecisionRole string // trade_allowed|observe_only|no_decision
	IncNAV       bool
	IncPerf      bool
	// IncDeploy scope 级资本资格（非逐资产 deployable 判据——official
	// managed deployable=本位 ∧ O-99995 asset capital_class 相交）。
	IncDeploy     bool
	EffectiveFrom time.Time
	EffectiveTo   *time.Time
	RetiredAt     *time.Time
	Source        string
	EvidenceRef   string
	Note          string
	UpdatedBy     string
	UpdatedAt     time.Time
}

// Included 该 scope 是否计入指定面（SSOT 列直读——无隐式推断）。
func (s Scope) Included(k IncludeKind) bool {
	switch k {
	case IncludeNAV:
		return s.IncNAV
	case IncludePerformance:
		return s.IncPerf
	case IncludeDeployableCapital:
		return s.IncDeploy
	}
	return false
}

// Index 读面索引：account_id 精确键 + venue 级兜底键（'venue:<v>'
// scope_id 形——无账户行的场外 scope 如 tron/cmc）。
type Index struct {
	byAccount map[string]Scope
	byVenue   map[string]Scope // 仅 venue:<v> 形 scope
}

// Load 全量载册（读败=err 透传 fail-closed——消费面不得静默按空集放行，
// 调用侧自决降级形）。
func Load(ctx context.Context, pool *pgxpool.Pool) (*Index, error) {
	rows, err := pool.Query(ctx, `SELECT scope_id,venue,account_id,login,
		lifecycle_state,capital_role,decision_role,
		include_in_nav,include_in_performance,include_in_deployable_capital,
		effective_from,effective_to,retired_at,source,evidence_ref,note,updated_by,updated_at
		FROM fin_capital_scope`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := &Index{byAccount: map[string]Scope{}, byVenue: map[string]Scope{}}
	for rows.Next() {
		var s Scope
		if err := rows.Scan(&s.ScopeID, &s.Venue, &s.AccountID, &s.Login,
			&s.Lifecycle, &s.CapitalRole, &s.DecisionRole,
			&s.IncNAV, &s.IncPerf, &s.IncDeploy,
			&s.EffectiveFrom, &s.EffectiveTo, &s.RetiredAt,
			&s.Source, &s.EvidenceRef, &s.Note, &s.UpdatedBy, &s.UpdatedAt); err != nil {
			return nil, err
		}
		if s.AccountID != "" {
			idx.byAccount[s.AccountID] = s
		} else {
			idx.byVenue[s.Venue] = s
		}
	}
	return idx, rows.Err()
}

// Resolve 账户粒度解析：accountID（fin_account.account_id 形
// 'venue:acct'）精确命中优先；未命中回落 venue:<v> 场外 scope；
// 双缺=未登记（ok=false——消费面按 fail-closed 语义自决，
// 本包不替调用侧裁"未登记=计入还是剔除"）。
func (x *Index) Resolve(accountID string) (Scope, bool) {
	if s, ok := x.byAccount[accountID]; ok {
		return s, true
	}
	// accountID='venue:rest' 形——剥前缀取 venue 段回落场外 scope。
	for i := 0; i < len(accountID); i++ {
		if accountID[i] == ':' {
			if s, ok := x.byVenue[accountID[:i]]; ok {
				return s, true
			}
			break
		}
	}
	return Scope{}, false
}

// Included 快捷判：解析+计入面合一（未登记=false——fail-closed
// 保守向：新 scope 未播种前不静默计入任何面）。
func (x *Index) Included(accountID string, k IncludeKind) bool {
	s, ok := x.Resolve(accountID)
	return ok && s.Included(k)
}

// Describe 诊断串（错标升件/快照明细用——四态全字段可读）。
func (s Scope) Describe() string {
	return fmt.Sprintf("%s[%s/%s/%s]", s.ScopeID, s.Lifecycle, s.CapitalRole, s.DecisionRole)
}
