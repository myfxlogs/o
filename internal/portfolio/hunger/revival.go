package hunger

import (
	"context"
	"fmt"
	"strings"
)

// stepTemplateRevival ②休眠模板族再评估：休眠族窗口内有 verdict='proposed'
// 评估=机会活着族睡着——带证据直启（DM 全权：模板族启停）；零证据=如实
// 记不启。每次启落 ops_event 参数调整行（旧值/新值/证据锚）。
// O-100005 治理豁免：owner/COS 显式禁用类（ban_premise_kind 非空非 'none'）
// 与人审闸（disabled_reason 载「待业主复审」——dirTrip kind='none' 钦定归
// 业主复审径）不得被本步越权复活；跳过行计数列名落本步 Note→ops_event。
func (s *Sensor) stepTemplateRevival(ctx context.Context, rep *Report) (StepResult, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,template,venue,enabled,state,
		coalesce(ban_premise_kind,''),coalesce(ban_premise,''),coalesce(disabled_reason,'')
		FROM fin_opp_template WHERE enabled=false OR state<>'enabled'`)
	if err != nil {
		return StepResult{Step: "休眠模板族再评估"}, err
	}
	type dormant struct {
		id                             int64
		template, venue                string
		enabled                        bool
		state                          string
		banKind, banPremise, disReason string
	}
	var all []dormant
	for rows.Next() {
		var d dormant
		if err := rows.Scan(&d.id, &d.template, &d.venue, &d.enabled, &d.state,
			&d.banKind, &d.banPremise, &d.disReason); err != nil {
			rows.Close()
			return StepResult{Step: "休眠模板族再评估"}, err
		}
		all = append(all, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return StepResult{Step: "休眠模板族再评估"}, err
	}
	res := StepResult{Step: "休眠模板族再评估", Note: fmt.Sprintf("休眠族%d个", len(all))}
	var skipped []string
	for _, d := range all {
		if why := revivalSkipWhy(d.banKind, d.banPremise, d.disReason); why != "" {
			skipped = append(skipped, fmt.Sprintf("%s@%s[%s]", d.template, d.venue, why))
			continue
		}
		var n int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
			WHERE template=$1 AND verdict='proposed' AND ts>=now()-make_interval(days=>$2)`,
			d.template, rep.WindowDays).Scan(&n); err != nil {
			return res, fmt.Errorf("复活证据读败 template=%s: %w", d.template, err)
		}
		if n == 0 {
			continue // 零证据不启——机会没醒族继续睡（证据行如实记）
		}
		old := fmt.Sprintf("enabled=%v/state=%s", d.enabled, d.state)
		if _, err := s.pool.Exec(ctx,
			`UPDATE fin_opp_template SET enabled=true,state='enabled' WHERE id=$1`, d.id); err != nil {
			return res, fmt.Errorf("族启败 template=%s: %w", d.template, err)
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,$2,$3,$4)`,
			hungerSeat, "参数调整", hungerTicket,
			fmt.Sprintf("target=fin_opp_template key=%s@%s 旧=%s 新=enabled=true/state=enabled 证据=proposed_eval×%d@窗%d天",
				d.template, d.venue, old, n, rep.WindowDays)); err != nil {
			return res, err
		}
		res.Acted = true
		res.Note += fmt.Sprintf(" 启:%s@%s(证据×%d)", d.template, d.venue, n)
	}
	if len(skipped) > 0 {
		res.Note += fmt.Sprintf(" 治理豁免%d不复活:%s", len(skipped), strings.Join(skipped, ","))
	}
	if !res.Acted {
		res.Note += " 零复活证据不启"
	}
	return res, nil
}

// revivalSkipWhy 治理豁免判据（O-100005）：复活步只管无主禁用的休眠族。
// 跳过因=ban_premise_kind 显式禁类（owner_order 业主令、venue_capability/
// apr_regime 前提禁=banrecheck 判词件径——非空非 'none' 一律挡，未知类
// fail-closed 同律）∨ ban_premise 在案（复核环治理面）∨ disabled_reason
// 载「待业主复审」（dirTrip kind='none' 钦定归业主复审径——dirline.go
// 226-231 在案，机核翻案=越权）。'none'+无前提+无待审=未收养候选等原
// 休眠语义照旧可复活（禁借机改义——spec②取证定案）。返回空串=可评估。
func revivalSkipWhy(banKind, banPremise, disReason string) string {
	var why []string
	if banKind != "" && banKind != "none" {
		why = append(why, "kind="+banKind)
	}
	if banPremise != "" {
		why = append(why, "premise在案")
	}
	if strings.Contains(disReason, "待业主复审") {
		why = append(why, "待业主复审")
	}
	return strings.Join(why, "+")
}
