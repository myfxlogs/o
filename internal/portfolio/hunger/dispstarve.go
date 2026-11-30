// dispstarve.go —— 派发道认领超时哨（工单O-48093——合并侧 landq_starved
// 有哨、派发侧裸奔实证#47444 静默 3h+；hungerTick 同槽探针族）：
//
//	ops_ticket_desk dispatchable 票（workable∧证=∧rank≤wip_limit——
//	真该被派发道拣走的集）龄超阈未认领→升件 esc_scope=dispatch_starved
//	归唤知处置（外派/加座/判废）。阈=dm.hunger.dispstarve_p{2,3}_hours
//	热启（P2>2h/P3>6h 钦定值种子 fin_0291；level 缺省按 P2 同 dispatch_
//	rank COALESCE 口径）。票龄=filed_ts——认领谓件只认 2h 窗内 claim，
//	超时未领=派发道断供非票慢。
//
// 边界钉死：只看 dispatchable——manual 锚/无证=票不在自动派发径
// （owner fwd 面自管，非本哨域）；workable 但 rank>wip_limit=背压
// 排队非断供不误报。升件走 escpost.Insert 唯一径（票抑闸——scope=
// dispatch_starved 工单在案自载期限压火+窗内未销去重 24h 同例）。
package hunger

import (
	"context"
	"fmt"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

const (
	dispStarveEscClass = "派发"
	dispStarveScope    = "dispatch_starved"
)

// ProbeDispatchStarve 派发超时一拍：阈键双读（缺/坏=fail-closed 上抛
// 归 hungerTick 自报位同族约定）→dispatchable 集龄判→超阈聚合升件。
func (s *Sensor) ProbeDispatchStarve(ctx context.Context) error {
	p2h, err := s.cfg.GetFloat("dm.hunger.dispstarve_p2_hours")
	if err != nil {
		return fmt.Errorf("派发超时 P2 阈键不可读: %w", err)
	}
	p3h, err := s.cfg.GetFloat("dm.hunger.dispstarve_p3_hours")
	if err != nil {
		return fmt.Errorf("派发超时 P3 阈键不可读: %w", err)
	}
	if p2h <= 0 || p3h <= 0 {
		return fmt.Errorf("派发超时阈非正（p2=%v p3=%v——键值坏 fail-closed）", p2h, p3h)
	}
	rows, err := s.pool.Query(ctx, `SELECT id, COALESCE(level,2), filed_ts, left(note,60)
		FROM ops_ticket_desk WHERE dispatchable IS TRUE ORDER BY id`)
	if err != nil {
		return fmt.Errorf("派发面读败: %w", err)
	}
	type starved struct {
		id    int64
		level int
		ageH  float64
		thH   float64
		note  string
	}
	var hits []starved
	for rows.Next() {
		var id int64
		var lvl int
		var filed time.Time
		var note string
		if err := rows.Scan(&id, &lvl, &filed, &note); err != nil {
			rows.Close()
			return fmt.Errorf("派发面扫败: %w", err)
		}
		th := p3h
		if lvl <= 2 {
			th = p2h
		}
		ageH := s.now().Sub(filed).Hours()
		if ageH > th {
			hits = append(hits, starved{id, lvl, ageH, th, note})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("派发面迭代败: %w", err)
	}
	if len(hits) == 0 {
		return nil
	}
	var b strings.Builder
	for i, h := range hits {
		if i > 0 {
			b.WriteString("；")
		}
		fmt.Fprintf(&b, "#%d(P%d,龄%.1fh>%.0fh阈)——%s", h.id, h.level, h.ageH, h.thH, h.note)
	}
	_, err = escpost.Insert(ctx, s.pool, dispStarveEscClass, dispStarveScope,
		fmt.Sprintf("派发/dispatch_starved: 派发道认领超时——dispatchable票龄超阈 %d 张：%s——归唤知处置（外派/加座/判废；合并侧landq_starved有哨派发侧本哨补齐，工单O-48093）",
			len(hits), b.String()), droughtDedupHours*time.Hour)
	return err
}
