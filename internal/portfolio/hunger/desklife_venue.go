package hunger

import (
	"context"
	"fmt"
)

// deskVenueStates venue 名→state 批量读面（锚径+兜底径共用——缺席
// =对象不可判，按 spec 禁线升件不直杀）。candidate 面缺席回退
// fin_venue_roster（O-45759——fin_0257 platform 改名后 venue:mt5 类
// 锚恒假缺席、裁定后 24h 复火烧唤醒位 #42509 实证）：venue∨platform
// 键命中 active/registered=前提活记 'active'；candidate 有行=其
// state 恒赢不回退（rejected 直销径不动），roster 只补缺席面。
func (s *Sensor) deskVenueStates(ctx context.Context, venues []string) (map[string]string, error) {
	out := map[string]string{}
	if len(venues) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT venue,state FROM fin_venue_candidate WHERE venue=ANY($1)`, venues)
	if err != nil {
		return nil, fmt.Errorf("venue 态面读败: %w", err)
	}
	for rows.Next() {
		var v, st string
		if err := rows.Scan(&v, &st); err != nil {
			rows.Close()
			return nil, fmt.Errorf("venue 态扫败: %w", err)
		}
		out[v] = st
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var miss []string
	for _, v := range venues {
		if _, ok := out[v]; !ok {
			miss = append(miss, v)
		}
	}
	if len(miss) == 0 {
		return out, nil
	}
	rows, err = s.pool.Query(ctx,
		`SELECT DISTINCT k FROM (
			SELECT venue AS k FROM fin_venue_roster
			 WHERE venue=ANY($1) AND state IN ('active','registered')
			UNION
			SELECT platform AS k FROM fin_venue_roster
			 WHERE platform=ANY($1) AND state IN ('active','registered')
		) t`, miss)
	if err != nil {
		return nil, fmt.Errorf("venue roster 回退面读败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("venue roster 回退扫败: %w", err)
		}
		if _, ok := out[k]; !ok {
			out[k] = "active"
		}
	}
	return out, rows.Err()
}
