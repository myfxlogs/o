// venue_cand.go —— fin_venue_candidate 台账桥频道拆分件（T-0301——行数闸
// 拆分；md 正本→SG 镜像 venue 自然键全量 upsert）。
package projector

import (
	"context"
	"fmt"
	"time"
)

// projectVenueCandidates 候选台账桥投影（T-0301——md 正本→SG 镜像上行，
// venue 自然键全量 upsert：metrics/state/last_request_at 三列随行不丢列；
// 10 行小表全量镜像零水印——md_signal 同款 latest-value 形）。
func (r *Runner) projectVenueCandidates(ctx context.Context) error {
	rows, err := r.md.Query(ctx, `SELECT id,ts,venue,kind,endpoints,maker_bps,taker_bps,
		min_notional_usd,kyc_ok,api_ok,withdraw_limit,metrics,evidence,state,last_request_at
		FROM fin_venue_candidate`)
	if err != nil {
		return fmt.Errorf("venue_candidate 查询: %w", err)
	}
	var batch [][]any
	var rec int
	for rows.Next() {
		var id int64
		var ts time.Time
		var venue, kind, state string
		var endpoints, metrics, evidence []byte
		var maker, taker, minN *string
		var kyc, api bool
		var wd string
		var lastReq *time.Time
		if err := rows.Scan(&id, &ts, &venue, &kind, &endpoints, &maker, &taker, &minN,
			&kyc, &api, &wd, &metrics, &evidence, &state, &lastReq); err != nil {
			rows.Close()
			return err
		}
		batch = append(batch, []any{id, ts, venue, kind, endpoints, maker, taker, minN,
			kyc, api, wd, metrics, evidence, state, lastReq})
		if state == "recommended" {
			rec++
		}
	}
	rows.Close()
	if err := batchExec(ctx, r.sg, uVenueCand, batch); err != nil {
		return fmt.Errorf("venue_candidate 投影: %w", err)
	}
	// T-0312 第二刀②：recommended>0 唤 ev_venue_req（空批不唤 R2 同款）。
	if rec > 0 {
		if _, err := r.sg.Exec(ctx, "SELECT pg_notify('ev_venue_req','')"); err != nil {
			return fmt.Errorf("venue_req notify: %w", err)
		}
	}
	return nil
}

// O-41373②：pick CTE 防撞迁 uEval 判例（mirror.go:128）——md id 被 SG 异
// venue 行占则 COALESCE(max(id),0)+1 另发号（投影臂=SG 本表唯一写方，
// 单写者下 max+1 无竞争）；同 venue 占用/空位仍携 md id 落，venue 自然键
// 冲突照旧走 ON CONFLICT (venue) DO UPDATE（2026-11-25 实证病灶：SG
// exness@12 残留行占 id=12 撞 md mt5@12→pkey 23505 整批回滚）。
const uVenueCand = `WITH pick AS (
	SELECT CASE WHEN EXISTS(SELECT 1 FROM fin_venue_candidate x WHERE x.id=$1
		AND x.venue IS DISTINCT FROM $3)
		THEN (SELECT COALESCE(max(id),0)+1 FROM fin_venue_candidate) ELSE $1 END AS id)
INSERT INTO fin_venue_candidate(id,ts,venue,kind,endpoints,maker_bps,taker_bps,
	min_notional_usd,kyc_ok,api_ok,withdraw_limit,metrics,evidence,state,last_request_at)
	SELECT pick.id,$2::timestamptz,$3,$4,$5::jsonb,$6::numeric,$7::numeric,$8::numeric,$9,$10,$11,$12::jsonb,$13::jsonb,$14,$15::timestamptz FROM pick
	ON CONFLICT (venue) DO UPDATE SET ts=EXCLUDED.ts,kind=EXCLUDED.kind,endpoints=EXCLUDED.endpoints,
		maker_bps=EXCLUDED.maker_bps,taker_bps=EXCLUDED.taker_bps,min_notional_usd=EXCLUDED.min_notional_usd,
		kyc_ok=EXCLUDED.kyc_ok,api_ok=EXCLUDED.api_ok,withdraw_limit=EXCLUDED.withdraw_limit,
		metrics=EXCLUDED.metrics,evidence=EXCLUDED.evidence,
		state=CASE WHEN fin_venue_candidate.state IN (SELECT state FROM fin_venue_terminal_state)
			THEN fin_venue_candidate.state ELSE EXCLUDED.state END,
		last_request_at=EXCLUDED.last_request_at`

// projectGhostTables 两幽灵表升桥投影（T-0303——md 正本→SG 化石表镜像：
// hypothesis=UNIQUE(venue,surface) 自然键全量 upsert（parked/dismissed 等非
// proposed 态随行）；template=uq_opp_template_struct 自然键全量 upsert。
// 均小表全量镜像零水印——venue_cand 同款形）。
func (r *Runner) projectGhostTables(ctx context.Context) error {
	// O-54617 回访降回标记消费（SG 标记→md 正本降回——先于本拍 upsert
	// 应用:降回语义正本化后镜像自然随行,SG 面不被 uHypo 全量 upsert 踩回；
	// ts>recalled_at 的 md 再 adopted 版不动——消费幂等,reapply=no-op）。
	if err := r.applyHypothesisRecallMarks(ctx); err != nil {
		return fmt.Errorf("hypothesis 回访标记消费: %w", err)
	}
	rows, err := r.md.Query(ctx, `SELECT id,ts,venue,surface,family,leg_primitives,requirements,state,evidence
		FROM fin_opp_hypothesis`)
	if err != nil {
		return fmt.Errorf("hypothesis 查询: %w", err)
	}
	var hb [][]any
	for rows.Next() {
		var id int64
		var ts time.Time
		var venue, surface, family, state string
		var legs, reqs, ev []byte
		if err := rows.Scan(&id, &ts, &venue, &surface, &family, &legs, &reqs, &state, &ev); err != nil {
			rows.Close()
			return err
		}
		hb = append(hb, []any{id, ts, venue, surface, family, legs, reqs, state, ev})
	}
	rows.Close()
	if err := batchExec(ctx, r.sg, uHypo, hb); err != nil {
		return fmt.Errorf("hypothesis 投影: %w", err)
	}
	rows2, err := r.md.Query(ctx, `SELECT id,template,venue,params,enabled,surface,state,
		disabled_reason,ban_premise,ban_premise_kind,banned_at,
		ban_last_verdict,ban_last_check_at
		FROM fin_opp_template`)
	if err != nil {
		return fmt.Errorf("template 查询: %w", err)
	}
	var tb [][]any
	for rows2.Next() {
		var id int64
		var template, venue string
		var params []byte
		var enabled bool
		var surface, state *string
		var disabledReason, banPremise, banPremiseKind *string
		var bannedAt, banLastCheckAt *time.Time
		var banLastVerdict *string
		if err := rows2.Scan(&id, &template, &venue, &params, &enabled, &surface, &state,
			&disabledReason, &banPremise, &banPremiseKind, &bannedAt,
			&banLastVerdict, &banLastCheckAt); err != nil {
			rows2.Close()
			return err
		}
		tb = append(tb, []any{id, template, venue, params, enabled, surface, state,
			disabledReason, banPremise, banPremiseKind, bannedAt,
			banLastVerdict, banLastCheckAt})
	}
	rows2.Close()
	return batchExec(ctx, r.sg, uTemplate, tb)
}

// applyHypothesisRecallMarks SG 回访标记→md 正本降回（O-54617——cmd/core
// 回访闸无 md 池,降回借本桥正本化;mark 行保留=审计痕,重复消费幂等）。
func (r *Runner) applyHypothesisRecallMarks(ctx context.Context) error {
	rows, err := r.sg.Query(ctx, `SELECT hypothesis_id,recalled_at FROM fin_hypothesis_recall_mark`)
	if err != nil {
		return fmt.Errorf("标记读: %w", err)
	}
	defer rows.Close()
	var ids []int64
	var ats []time.Time
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return err
		}
		ids = append(ids, id)
		ats = append(ats, at)
	}
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return err
	}
	_, err = r.md.Exec(ctx, `UPDATE fin_opp_hypothesis h SET state='parked',ts=now()
		FROM (SELECT * FROM unnest($1::bigint[],$2::timestamptz[])) m(id,at)
		WHERE h.id=m.id AND h.state='adopted' AND h.ts<=m.at`, ids, ats)
	return err
}

const uHypo = `INSERT INTO fin_opp_hypothesis(id,ts,venue,surface,family,leg_primitives,requirements,state,evidence)
	VALUES($1,$2::timestamptz,$3,$4,$5,$6::jsonb,$7::jsonb,$8,$9::jsonb)
	ON CONFLICT (venue,surface) DO UPDATE SET ts=EXCLUDED.ts,family=EXCLUDED.family,
		leg_primitives=EXCLUDED.leg_primitives,requirements=EXCLUDED.requirements,
		state=EXCLUDED.state,evidence=EXCLUDED.evidence`

const uTemplate = `INSERT INTO fin_opp_template(id,template,venue,params,enabled,surface,state,
	disabled_reason,ban_premise,ban_premise_kind,banned_at,
	ban_last_verdict,ban_last_check_at)
	VALUES($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,$10,$11,$12,$13)
	ON CONFLICT (template,venue,(COALESCE(surface,''))) DO UPDATE SET params=EXCLUDED.params,
		enabled=EXCLUDED.enabled,surface=EXCLUDED.surface,state=EXCLUDED.state,
		disabled_reason=EXCLUDED.disabled_reason,ban_premise=EXCLUDED.ban_premise,
		ban_premise_kind=EXCLUDED.ban_premise_kind,banned_at=EXCLUDED.banned_at,
		ban_last_verdict=EXCLUDED.ban_last_verdict,ban_last_check_at=EXCLUDED.ban_last_check_at`
