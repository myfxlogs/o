// desklife_lifespan.go —— O-70090 票生命周期闭环③明杀正当化
// （desklife_landing.go 同票拆分——check-lines 300 棘轮）：
//
// deskLifespanSweep 两段：①机杀挂起超期无裁→废案销；②workable
// 票 level P3 零活动>P3d / P2 >P2d（dm.hunger.desk_kill_p*_days
// fail-closed 键）→机杀挂起（挂起条件=裁定→adjudication→rulable
// 留人命）+desk_lifespan 升件。复活径=处置席重立或「工单#N复开」
// act（fin_0341 latest-of{close,reopen} 语义在案）。禁误杀硬条款
// 同 desklife：claimed/rulable/susp 非空票一律不碰。
package hunger

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// deskLifespanSweep 明杀正当化两段：①机杀挂起超期无裁→废案销；
// ②workable P3/P2 超龄零活动→机杀挂起+升件（先废案后挂起——
// 超期件不再二次挂起）。
func (s *Sensor) deskLifespanSweep(ctx context.Context) error {
	p3, err := s.cfg.GetInt("dm.hunger.desk_kill_p3_days")
	if err != nil {
		return fmt.Errorf("P3明杀阈键不可读: %w", err)
	}
	p2, err := s.cfg.GetInt("dm.hunger.desk_kill_p2_days")
	if err != nil {
		return fmt.Errorf("P2明杀阈键不可读: %w", err)
	}
	if p3 <= 0 || p2 <= 0 {
		return fmt.Errorf("明杀阈值非正（p3=%d p2=%d——键值坏 fail-closed）", p3, p2)
	}
	if err := s.deskLifespanAbandon(ctx); err != nil {
		return err
	}
	return s.deskLifespanSuspend(ctx, p3, p2)
}

// deskSuspMarkPrior 票是否已有机杀挂起史（一次性挂起不循环保——
// 挂起窗即裁决窗，窗尽归废案段不再重挂）。
func (s *Sensor) deskSuspMarkPrior(ctx context.Context, tid int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM ops_event e
		WHERE e.event='处置' AND e.note ~ '挂起条件='
		  AND e.note ~ '机杀'
		  AND e.note ~ ('工单#'||$1||'([^0-9]|$)'))`, strconv.FormatInt(tid, 10)).Scan(&ok)
	return ok, err
}

// deskLifespanAbandon ①废案段：机杀挂起行挂起期限窗尽（默认72h）
// 且其后无 resume/close/reopen act、票仍未销→销——机杀废案。
func (s *Sensor) deskLifespanAbandon(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT id, ts, note FROM ops_event
		WHERE event='处置' AND note ~ '挂起条件=' AND note ~ '机杀'
		  AND ts > now()-interval '30 days'`)
	if err != nil {
		return fmt.Errorf("废案面读败: %w", err)
	}
	type susp struct {
		id   int64
		ts   time.Time
		note string
	}
	var susps []susp
	for rows.Next() {
		var x susp
		if err := rows.Scan(&x.id, &x.ts, &x.note); err != nil {
			rows.Close()
			return fmt.Errorf("废案扫败: %w", err)
		}
		susps = append(susps, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("废案迭代败: %w", err)
	}
	seen := map[int64]bool{}
	for _, x := range susps {
		m := deskSuspTid.FindStringSubmatch(x.note)
		if m == nil {
			continue
		}
		tid, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			continue
		}
		if seen[tid] {
			continue // 同票多挂起行取首见——窗尽判据按最早挂起已足
		}
		seen[tid] = true
		hours := 72
		if hm := deskSuspHours.FindStringSubmatch(x.note); hm != nil {
			if h, err := strconv.Atoi(hm[1]); err == nil && h > 0 {
				hours = h
			}
		}
		if x.ts.Add(time.Duration(hours) * time.Hour).After(time.Now()) {
			continue // 挂起窗未尽——候裁中不碰
		}
		var open bool
		if err := s.pool.QueryRow(ctx,
			`SELECT COALESCE(closed,false) IS NOT TRUE FROM ops_ticket_desk WHERE id=$1`,
			tid).Scan(&open); err != nil || !open {
			continue // 票销/不在桌=不碰（读败保守跳过）
		}
		var revived bool
		if err := s.pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM ops_event_act a
			  WHERE a.rel=$1 AND a.ts>$2 AND a.act IN ('resume','close','reopen'))`,
			tid, x.ts).Scan(&revived); err != nil || revived {
			continue
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES($1,'处置','工单',$2)`,
			"落地件",
			fmt.Sprintf("工单#%d 销——机杀废案：P级超龄候裁窗尽无裁（机杀挂起%s+%dh——复活径=处置席重立工单或注「工单#%d复开——<理由>」翻盘——O-70090）",
				tid, x.ts.Format("01-02 15:04"), hours, tid)); err != nil {
			return fmt.Errorf("废案销行写败 id=%d: %w", tid, err)
		}
	}
	return nil
}

// deskLifespanSuspend ②挂起段：workable 票 P3 零活动>P3d / P2
// >P2d 且无机杀挂起史→机杀挂起（裁定→rulable 留人命）+desk_lifespan
// 升件一次窗。
func (s *Sensor) deskLifespanSuspend(ctx context.Context, p3, p2 int64) error {
	rows, err := s.pool.Query(ctx, `SELECT id, level, COALESCE(last_active,filed_ts), left(COALESCE(note,''),60)
		FROM ops_ticket_desk
		WHERE closed IS NOT TRUE AND workable AND level IN (2,3)
		  AND last_active < now() - make_interval(days => CASE level WHEN 3 THEN $1::int ELSE $2::int END)`,
		p3, p2)
	if err != nil {
		return fmt.Errorf("明杀挂起面读败: %w", err)
	}
	type cand struct {
		id    int64
		level int
		la    time.Time
		note  string
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.level, &c.la, &c.note); err != nil {
			rows.Close()
			return fmt.Errorf("明杀挂起扫败: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("明杀挂起迭代败: %w", err)
	}
	for _, c := range cands {
		prior, err := s.deskSuspMarkPrior(ctx, c.id)
		if err != nil {
			return fmt.Errorf("机杀史读败 id=%d: %w", c.id, err)
		}
		if prior {
			continue // 已挂起过——窗尽归废案段，本段不重挂
		}
		days := p3
		if c.level == 2 {
			days = p2
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note)
			 VALUES($1,'处置','工单',$2)`,
			"自我",
			fmt.Sprintf("工单#%d 挂起条件=裁定——P%d级超龄未领机杀候裁（零活动>%dd阈值dm.hunger.desk_kill_p%d_days——O-70090明杀正当化） 挂起期限=72h",
				c.id, c.level, days, c.level)); err != nil {
			return fmt.Errorf("机杀挂起写败 id=%d: %w", c.id, err)
		}
		note := fmt.Sprintf("票桌明杀：工单#%d（P%d）零活动>%dd未领——机杀挂起候裁72h窗，窗尽无裁自动废案（desklife lifespan）原题：%s",
			c.id, c.level, days, c.note)
		if err := s.deskEscOnce(ctx, deskLifespanEscClass, strconv.FormatInt(c.id, 10), note, 24); err != nil {
			return err
		}
	}
	return nil
}
