package capscope

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RetireResult 退役事务回执（审计行 id 供调用侧引用）。
type RetireResult struct {
	ScopeID     string
	AccountShut bool // fin_account operational 对齐关闭行数
	RosterOff   []string
	AuditID     int64
}

// Retire 资本范围退役工作流（O-99980 spec⑤）——一次操作原子完成：
// ①scope 行 lifecycle→retired + effective_to/retired_at 钉死 +
//
//	decision_role→no_decision + include_in_* 全 false（历史行保留
//	不删——effective_from/to 窗口=审计链）；②fin_account operational
//	对齐 state='closed'（账户死活归账册，资本归 scope——两册分工）；
//
// ③venue 下已无 active+trade_allowed scope 时 fin_venue_roster
//
//	active→disabled（停止执行/新开——venue 面最后一活口关死才动
//	roster，多 scope venue 不误伤）；④ops_event 审计行同事务落账
//	（seat=dashboard-ui 族——表外事件不设闸先例 account_state.go）。
//
// 残余权益标记=note 强制要求非空（调用侧须写「残余权益待处理」类
// 交代——退役不抹历史仓位/余额事实）。幂等：已 retired 重入=报错
// 不静默吞（重复退役=流程异常须显形）。
func Retire(ctx context.Context, pool *pgxpool.Pool, scopeID, actor, note string) (*RetireResult, error) {
	if note == "" {
		return nil, fmt.Errorf("退役 note 必填——残余权益/凭据/历史处置交代不得空")
	}
	res := &RetireResult{ScopeID: scopeID}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var life string
		var venue string
		err := tx.QueryRow(ctx,
			`SELECT lifecycle_state,venue FROM fin_capital_scope
			 WHERE scope_id=$1 FOR UPDATE`, scopeID).Scan(&life, &venue)
		if err == pgx.ErrNoRows {
			return fmt.Errorf("scope %q 未登记——退役对象必须先在册", scopeID)
		}
		if err != nil {
			return err
		}
		if life == "retired" {
			return fmt.Errorf("scope %q 已 retired——重复退役=流程异常显形不静默", scopeID)
		}
		tag, err := tx.Exec(ctx,
			`UPDATE fin_capital_scope SET
			   lifecycle_state='retired', decision_role='no_decision',
			   include_in_nav=false, include_in_performance=false,
			   include_in_deployable_capital=false,
			   effective_to=COALESCE(effective_to,now()), retired_at=now(),
			   note=$2, updated_by=$3, updated_at=now()
			 WHERE scope_id=$1`, scopeID, note, actor)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("scope %q 更新零行", scopeID)
		}
		// ②fin_account operational 对齐（无账户行的 venue:<v> 场外
		// scope 自然跳过——RowsAffected=0 非错）。
		tag, err = tx.Exec(ctx,
			`UPDATE fin_account SET state='closed'
			 WHERE account_id=$1 AND state='active'`, scopeID)
		if err != nil {
			return err
		}
		res.AccountShut = tag.RowsAffected() > 0
		// ③venue 级 roster 关闭——仅当该 venue 已无 active+trade
		// _allowed scope（多账户 venue 不误伤；roster=operational
		// 面，资本判据仍归 scope）。
		var live int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM fin_capital_scope
			 WHERE venue=$1 AND lifecycle_state='active'
			   AND decision_role='trade_allowed'`, venue).Scan(&live); err != nil {
			return err
		}
		if live == 0 {
			tag, err = tx.Exec(ctx,
				`UPDATE fin_venue_roster SET state='disabled', updated_at=now()
				 WHERE venue=$1 AND state='active'`, venue)
			if err != nil {
				return err
			}
			if tag.RowsAffected() > 0 {
				res.RosterOff = append(res.RosterOff, venue)
			}
		}
		// ④审计行（esc_scope=scope_id——错标探针指纹面可对拍）。
		var auditID int64
		err = tx.QueryRow(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note,esc_scope)
			 VALUES('dashboard-ui','资本范围退役','O-99980',$1,$2)
			 RETURNING id`,
			fmt.Sprintf("scope=%s actor=%s venue=%s acct_shut=%v roster_off=%v note=%s",
				scopeID, actor, venue, res.AccountShut, res.RosterOff, note),
			scopeID).Scan(&auditID)
		if err != nil {
			return err
		}
		res.AuditID = auditID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ScopeSnap 单 scope 快照行（四态明细——业绩/资本快照消费面）。
type ScopeSnap struct {
	ScopeID     string `json:"scope_id"`
	Venue       string `json:"venue"`
	Lifecycle   string `json:"lifecycle_state"`
	CapitalRole string `json:"capital_role"`
	IncNAV      bool   `json:"include_in_nav"`
	IncPerf     bool   `json:"include_in_performance"`
	// IncDeploy scope 级资本资格开关——非 scope 内逐资产 deployable
	// 判据（official managed deployable 须 ∩ O-99995 asset
	// capital_class，CTO 2026-12-10 接口裁定）。
	IncDeploy bool   `json:"include_in_deployable_capital"`
	Note      string `json:"note,omitempty"`
}

// Snapshot 资本范围四态快照（spec⑥——active/retired/excluded/pending
// 逐 scope 明细禁止只给总额）。读败=err 透传（消费面 fail-closed
// 显式缺席不静默给零）。
func Snapshot(ctx context.Context, pool *pgxpool.Pool) (map[string][]ScopeSnap, error) {
	rows, err := pool.Query(ctx,
		`SELECT scope_id,venue,lifecycle_state,capital_role,
		        include_in_nav,include_in_performance,include_in_deployable_capital,note
		 FROM fin_capital_scope ORDER BY venue,scope_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]ScopeSnap{
		"active": {}, "retired": {}, "excluded": {}, "pending": {},
	}
	for rows.Next() {
		var s ScopeSnap
		if err := rows.Scan(&s.ScopeID, &s.Venue, &s.Lifecycle, &s.CapitalRole,
			&s.IncNAV, &s.IncPerf, &s.IncDeploy, &s.Note); err != nil {
			return nil, err
		}
		out[s.Lifecycle] = append(out[s.Lifecycle], s)
	}
	return out, rows.Err()
}

// DescribeAt 诊断时点（快照 note 用——effective 窗口可追溯）。
func (s Scope) DescribeAt(now time.Time) string {
	return fmt.Sprintf("%s life=%s from=%s", s.ScopeID, s.Lifecycle,
		s.EffectiveFrom.Format("2006-01-02"))
}
