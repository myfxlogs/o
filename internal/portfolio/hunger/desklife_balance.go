// desklife_balance.go —— O-70270 票桌产销平衡两新扫（挂
// ProbeDeskLifecycle 同槽，单面败上抛归 hungerTick 自报位）：
//
// ①deskClaimReclaim 认领死线回收簿记（件3）：视图 claim_until
//
//	（逐claim死线=认领期限=Nh note∥sem.claim_ttl_h∥
//	ticket_desk.claim_ttl_hours∥8h 之 max）<now()∧票未销→
//	「认领死线逾期回收」处置行落账一次/claim代（claim#<事件id>
//	去重）。自动回桌/池本身=视图语义（claimed=false→workable/
//	in_pool 复现非本扫动作）——本扫只产 worker 信誉簿记事实：
//	原认领席+unit+死线入 note，ops_event append-only 账。
//
// ②deskAdjOverdue 方向票裁决死线催办（件4）：tier='adjudication'
//
//	∧adj_deadline（last_active+ticket_desk.adj_ttl_days 缺省7d）
//	逾期→adj_overdue 升件 24h 窗去重——裁决三径（升格作业票/
//	销案归档/处置展期）归 ops_esc_pending→dispatch 唤知拍+
//	自我席处置径，本扫=死线事实面不代裁。
//
// 禁误杀硬条款同 desklife：只写簿记/升件不动票态；回收行
// act=note（非 close/promote/suspend——正则面逐件核过）。
package hunger

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

const deskAdjOverdueEscClass = "adj_overdue"

// deskClaimReclaim 认领死线回收簿记——claim_until 逾期未销票逐
// claim 代落一行（dedup 键=最新 claim 源事件 id）。
func (s *Sensor) deskClaimReclaim(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT d.id, d.tier, d.claim_until,
		lc.act_id, lc.seat, lc.unit
		FROM ops_ticket_desk d
		JOIN LATERAL (
			SELECT a.id AS act_id, ce.seat,
			       substring(ce.note,'unit=([A-Za-z0-9_-]+)') AS unit
			  FROM ops_event_act a JOIN ops_event ce ON ce.id=a.id
			 WHERE a.rel=d.id AND a.act='claim'
			 ORDER BY a.ts DESC LIMIT 1) lc ON true
		WHERE d.closed IS NOT TRUE
		  AND d.claim_until IS NOT NULL AND d.claim_until < now()`)
	if err != nil {
		return fmt.Errorf("认领回收面读败: %w", err)
	}
	type cand struct {
		id    int64
		tier  string
		until time.Time
		actID int64
		seat  string
		unit  *string
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.tier, &c.until, &c.actID, &c.seat, &c.unit); err != nil {
			rows.Close()
			return fmt.Errorf("认领回收扫败: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("认领回收迭代败: %w", err)
	}
	for _, c := range cands {
		var dup bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ops_event
			WHERE event='处置' AND note ~ '认领死线逾期回收'
			  AND note ~ ('claim#'||$1||'([^0-9]|$)'))`,
			strconv.FormatInt(c.actID, 10)).Scan(&dup); err != nil {
			return fmt.Errorf("认领回收去重读败 id=%d: %w", c.id, err)
		}
		if dup {
			continue
		}
		unit := ""
		if c.unit != nil {
			unit = *c.unit
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES($1,'处置','工单',$2)`,
			"自我",
			fmt.Sprintf("工单#%d 认领死线逾期回收——claim#%d claim_until=%s 原认领席=%s unit=%s（死线绑定自动回%s——worker信誉簿记O-70270件3）",
				c.id, c.actID, c.until.Format("01-02 15:04"), c.seat, unit, c.tier)); err != nil {
			return fmt.Errorf("认领回收写败 id=%d: %w", c.id, err)
		}
	}
	return nil
}

// deskAdjOverdue 方向票裁决死线催办——adj_deadline 逾期升件一次
// /24h 窗（裁决三径归唤知/自我席，本扫只产死线事实面）。
func (s *Sensor) deskAdjOverdue(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT id, adj_deadline, adj_owner,
		COALESCE(left(note,60),'')
		FROM ops_ticket_desk
		WHERE tier='adjudication' AND closed IS NOT TRUE
		  AND adj_deadline IS NOT NULL AND adj_deadline < now()`)
	if err != nil {
		return fmt.Errorf("裁决逾期面读败: %w", err)
	}
	type cand struct {
		id    int64
		until time.Time
		owner *string
		note  string
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.until, &c.owner, &c.note); err != nil {
			rows.Close()
			return fmt.Errorf("裁决逾期扫败: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("裁决逾期迭代败: %w", err)
	}
	for _, c := range cands {
		owner := "目标发起器官"
		if c.owner != nil && *c.owner != "" {
			owner = *c.owner
		}
		note := fmt.Sprintf("方向票裁决死线逾期：工单#%d（裁决席=%s adj_deadline=%s）——裁决三径=处置「工单#%d 升格作业票」转施工/「工单#%d 销」归档/处置展期行续命（desklife balance 件4）原题：%s",
			c.id, owner, c.until.Format("01-02 15:04"), c.id, c.id, c.note)
		if err := s.deskEscOnce(ctx, deskAdjOverdueEscClass,
			strconv.FormatInt(c.id, 10), note, 24); err != nil {
			return err
		}
	}
	return nil
}
