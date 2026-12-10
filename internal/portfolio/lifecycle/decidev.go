package lifecycle

import (
	"context"
	"encoding/json"
	"time"
)

// decidev.go —— O-99830 决策时点证据快照：fin_position.reason_kv 落仓时
// 携带「为何此刻开此仓」的判定面证据（评估原文/提案态/入场判词/宏观窗
// 判词+当日事件清单）——事后审计不再靠外键回查时点态（dir_perp_mom
// FOMC 窗内延开案：仓落账时评估已陈、提案已退役，reason_kv 只载外键
// 无法自证决策依据）。
// 快照在 lifecycle 判词链全过、r.op.Open 前组装——决策时点=快照时点；
// 读败降级缺字段不阻钱径（归因面不阻律同 posreason.OpenAttribution）。

// decisionEvidence 组装快照 json.RawMessage——nil=组败（调用侧照常开仓，
// reason_kv 仅缺 decision_evidence 键）。
func (r *Runner) decisionEvidence(ctx context.Context, spec OpenSpec, entryWhy string) json.RawMessage {
	snap := map[string]any{
		"strategy_ref":    spec.StrategyRef,
		"template":        spec.Template,
		"venue":           spec.Venue,
		"inst_id":         spec.InstID,
		"direction":       spec.Direction,
		"entry_condition": entryWhy,
		"captured_at":     time.Now().UTC().Format(time.RFC3339),
	}
	// 评估原文：信号键最新 fin_opp_eval——evidence jsonb 原样嵌入
	// （z/mom/net_apr/last_bar_ts/signal_age*/verdict/ts 全载防字段漂移）。
	var evTS time.Time
	var verdict string
	var evRaw []byte
	if err := r.pool.QueryRow(ctx, `SELECT ts,verdict,evidence FROM fin_opp_eval
		WHERE inst_id=$1 AND template=$2 AND direction=$3
		ORDER BY id DESC LIMIT 1`,
		spec.InstID, spec.Template, spec.Direction).Scan(&evTS, &verdict, &evRaw); err == nil {
		var ev map[string]any
		if json.Unmarshal(evRaw, &ev) == nil {
			snap["eval"] = map[string]any{
				"ts": evTS.UTC().Format(time.RFC3339), "verdict": verdict, "evidence": ev,
			}
		}
	}
	// 提案态：同键最新提案（eval_id→fin_opp_eval 键序）——state/
	// retire_reason/生命周期时点全载（退役提案带因可审）。
	var pid int64
	var pstate, preason string
	var pcreated time.Time
	var pretired *time.Time
	if err := r.pool.QueryRow(ctx, `SELECT p.id,p.state,COALESCE(p.retire_reason,''),
		p.created_at,p.retired_at
		FROM fin_proposal p JOIN fin_opp_eval e ON e.id=p.eval_id
		WHERE e.inst_id=$1 AND e.template=$2 AND e.direction=$3
		ORDER BY p.id DESC LIMIT 1`,
		spec.InstID, spec.Template, spec.Direction).
		Scan(&pid, &pstate, &preason, &pcreated, &pretired); err == nil {
		pr := map[string]any{
			"id": pid, "state": pstate, "retire_reason": preason,
			"created_at": pcreated.UTC().Format(time.RFC3339),
		}
		if pretired != nil {
			pr["retired_at"] = pretired.UTC().Format(time.RFC3339)
		}
		snap["proposal"] = pr
	}
	// 宏观窗判词+当日事件清单——「宏观窗延迟原因」可重构：提案
	// created_at vs 事件 event_ts±120min 窗 vs captured_at 三点定距。
	mok, mwhy := r.macroEventGate(ctx)
	snap["macro_gate"] = map[string]any{"allow": mok, "why": mwhy}
	if rows, err := r.pool.Query(ctx, `SELECT kind,title,event_ts
		FROM md_macro_event_ts
		WHERE (event_ts AT TIME ZONE 'UTC')::date = (now() AT TIME ZONE 'UTC')::date
		ORDER BY event_ts`); err == nil {
		var evs []map[string]any
		for rows.Next() {
			var k, t string
			var ets time.Time
			if rows.Scan(&k, &t, &ets) == nil {
				evs = append(evs, map[string]any{
					"kind": k, "title": t, "event_ts": ets.UTC().Format(time.RFC3339)})
			}
		}
		rows.Close()
		if len(evs) > 0 {
			snap["macro_events_today"] = evs
		}
	}
	out, err := json.Marshal(snap)
	if err != nil {
		return nil
	}
	return out
}
