// reverse.go —— 反向桥面（T-0172/D-0030 §五延伸）：SG 正本 fin_strategy/
// fin_venue_untradeable → PG-md 只读副本。全表 diff 搬运（行量百级，仅差行过
// 隧道）；ev_strategy 帧（fin_0028 在册）即发唤醒+期界对账兜底。研究面只读
// （写权唯一=本臂）；正本无删径（state 表零删——retention sweep 白名单闭集），
// 副本 upsert-only。numeric 以文本搬运保精度（mirror.go 同律）。
package projector

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const qStrategyRev = `SELECT id,inst_id,template_ref,proposal_ref,state,notional_usd::text,
	criteria::text,entered_at,created_at,venue,direction,hypothesis_ref FROM fin_strategy`

const qUntradeableRev = `SELECT inst_id,code,msg,first_rejected_at FROM fin_venue_untradeable`

// T-0214：md_earn_rate 反向桥——SG earn 臂写的现率正本（fin 链副本）→盒
// PG-md 评估面（evalCarry 读面——md_* 表域反向桥首例；PK venue+ccy 最新赢
// upsert，与正向 D-0018 同构）。
const qEarnRateRev = `SELECT venue,ccy,rate::text,ts FROM md_earn_rate`

const uEarnRateMirror = `INSERT INTO md_earn_rate(ts,venue,ccy,rate)
	VALUES($4::timestamptz,$1,$2,$3::numeric)
	ON CONFLICT (venue,ccy) DO UPDATE SET ts=EXCLUDED.ts,rate=EXCLUDED.rate
		WHERE md_earn_rate.ts < EXCLUDED.ts`

// 副本落地面（md 侧 upsert——id/inst_id 键全列覆写，SG 正本赢）。
const uStrategyMirror = `INSERT INTO fin_strategy(id,inst_id,template_ref,proposal_ref,state,
	notional_usd,entered_at,criteria,created_at,venue,direction,hypothesis_ref)
	VALUES($1,$2,$3,$4,$5,$6::numeric,$7::timestamptz,$8::jsonb,$9::timestamptz,$10,$11,$12)
	ON CONFLICT (id) DO UPDATE SET inst_id=EXCLUDED.inst_id,template_ref=EXCLUDED.template_ref,
		proposal_ref=EXCLUDED.proposal_ref,state=EXCLUDED.state,notional_usd=EXCLUDED.notional_usd,
		entered_at=EXCLUDED.entered_at,criteria=EXCLUDED.criteria,created_at=EXCLUDED.created_at,
		venue=EXCLUDED.venue,direction=EXCLUDED.direction,hypothesis_ref=EXCLUDED.hypothesis_ref`

const uUntradeableMirror = `INSERT INTO fin_venue_untradeable(inst_id,code,msg,first_rejected_at)
	VALUES($1,$2,$3,$4::timestamptz)
	ON CONFLICT (inst_id) DO UPDATE SET code=EXCLUDED.code,msg=EXCLUDED.msg,
		first_rejected_at=EXCLUDED.first_rejected_at`

type strategyRow struct {
	inst, tmpl, state string
	proposal          *int64
	notional, crit    *string
	entered, created  time.Time
	venue, dir        string
	hypRef            *int64
}

// reverseStrategies 策略正本→副本全表 diff（dedupe 闸读面——funding persist/
// dcd eval 提案闸 fin_strategy 计数不再 42P01）。
func (r *Runner) reverseStrategies(ctx context.Context) error {
	sgRows, err := r.sg.Query(ctx, qStrategyRev)
	if err != nil {
		return fmt.Errorf("strategy 正本读: %w", err)
	}
	want := map[int64]strategyRow{}
	defer sgRows.Close()
	for sgRows.Next() {
		var id int64
		var s strategyRow
		if err := sgRows.Scan(&id, &s.inst, &s.tmpl, &s.proposal, &s.state,
			&s.notional, &s.crit, &s.entered, &s.created, &s.venue, &s.dir, &s.hypRef); err != nil {
			return err
		}
		want[id] = s
	}
	if err := sgRows.Err(); err != nil {
		return err
	}
	have := map[int64]strategyRow{}
	mdRows, err := r.md.Query(ctx, qStrategyRev)
	if err != nil {
		return fmt.Errorf("strategy 副本读: %w", err)
	}
	defer mdRows.Close()
	for mdRows.Next() {
		var id int64
		var s strategyRow
		if err := mdRows.Scan(&id, &s.inst, &s.tmpl, &s.proposal, &s.state,
			&s.notional, &s.crit, &s.entered, &s.created, &s.venue, &s.dir, &s.hypRef); err != nil {
			return err
		}
		have[id] = s
	}
	if err := mdRows.Err(); err != nil {
		return err
	}
	var batch [][]any
	for id, s := range want {
		if h, ok := have[id]; !ok || h != s {
			batch = append(batch, []any{id, s.inst, s.tmpl, s.proposal, s.state,
				s.notional, s.entered, s.crit, s.created, s.venue, s.dir, s.hypRef})
		}
	}
	return batchExec(ctx, r.md, uStrategyMirror, batch)
}

// reverseUntradeable 黑名单正本→副本全表 diff（起草闸读面——spotLegOK/
// gapscan classify/hypothesis xcarry 滤除恢复；正本学习入册低频，期界对账
// 兜底足够，无独立事件帧）。
func (r *Runner) reverseUntradeable(ctx context.Context) error {
	sgRows, err := r.sg.Query(ctx, qUntradeableRev)
	if err != nil {
		return fmt.Errorf("untradeable 正本读: %w", err)
	}
	type row struct {
		code, msg string
		at        time.Time
	}
	want := map[string]row{}
	defer sgRows.Close()
	for sgRows.Next() {
		var inst string
		var x row
		if err := sgRows.Scan(&inst, &x.code, &x.msg, &x.at); err != nil {
			return err
		}
		want[inst] = x
	}
	if err := sgRows.Err(); err != nil {
		return err
	}
	have := map[string]row{}
	mdRows, err := r.md.Query(ctx, qUntradeableRev)
	if err != nil {
		return fmt.Errorf("untradeable 副本读: %w", err)
	}
	defer mdRows.Close()
	for mdRows.Next() {
		var inst string
		var x row
		if err := mdRows.Scan(&inst, &x.code, &x.msg, &x.at); err != nil {
			return err
		}
		have[inst] = x
	}
	if err := mdRows.Err(); err != nil {
		return err
	}
	var batch [][]any
	for inst, x := range want {
		if h, ok := have[inst]; !ok || h != x {
			batch = append(batch, []any{inst, x.code, x.msg, x.at})
		}
	}
	return batchExec(ctx, r.md, uUntradeableMirror, batch)
}

// reverseSubRequests 用户意图晋升请求正本→副本全表 diff（T-0412 意图晋级
// 径——dashboard 建单（提醒/自选）在目录未订阅符同事务落 fin_sub_request
// requester='user_intent' SG 正本；ev_subreq 帧（fin_0128 触发器）即发+
// Reconcile 期界兜底→md 副本→collector SubRequestArm UNION 拾取流式采）。
// requester 域切写权：'user_intent'=SG 正本（本臂唯一 md 写者——正向桥
// projectSubRequests 同域豁免防双源互覆）；余 requester=md 正本照旧正向。
func (r *Runner) reverseSubRequests(ctx context.Context) error {
	type row struct {
		venue, inst, requester, state, reason string
		ts, recv                              time.Time
	}
	fetch := func(pool *pgxpool.Pool) (map[[2]string]row, error) {
		rows, err := pool.Query(ctx, `SELECT venue,inst_id,requester,state,reason,ts,recv_ts
			FROM fin_sub_request WHERE requester='user_intent'`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := map[[2]string]row{}
		for rows.Next() {
			var x row
			if err := rows.Scan(&x.venue, &x.inst, &x.requester, &x.state,
				&x.reason, &x.ts, &x.recv); err != nil {
				return nil, err
			}
			out[[2]string{x.venue, x.inst}] = x
		}
		return out, rows.Err()
	}
	want, err := fetch(r.sg)
	if err != nil {
		return fmt.Errorf("sub_request 正本读: %w", err)
	}
	have, err := fetch(r.md)
	if err != nil {
		return fmt.Errorf("sub_request 副本读: %w", err)
	}
	var batch [][]any
	for k, x := range want {
		if h, ok := have[k]; !ok || h.state != x.state || h.reason != x.reason ||
			!h.ts.Equal(x.ts) || !h.recv.Equal(x.recv) {
			batch = append(batch, []any{x.ts, x.venue, x.inst, x.requester,
				x.state, x.reason, x.recv})
		}
	}
	return batchExec(ctx, r.md, uSubReqMirror, batch)
}

const uSubReqMirror = `INSERT INTO fin_sub_request(ts,venue,inst_id,requester,state,reason,recv_ts)
	VALUES($1::timestamptz,$2,$3,$4,$5,$6,$7::timestamptz)
	ON CONFLICT (venue,inst_id,requester) DO UPDATE SET ts=EXCLUDED.ts,
		state=EXCLUDED.state,reason=EXCLUDED.reason,recv_ts=EXCLUDED.recv_ts`

// reverseEarnRate Earn 现率正本→副本全表 diff（T-0214——低频小表，期界对账
// 兜底足够；evalCarry 盒侧利率事实行自此非空集）。
func (r *Runner) reverseEarnRate(ctx context.Context) error {
	type row struct {
		rate string
		ts   time.Time
	}
	fetch := func(pool *pgxpool.Pool) (map[[2]string]row, error) {
		rows, err := pool.Query(ctx, qEarnRateRev)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := map[[2]string]row{}
		for rows.Next() {
			var v, c string
			var x row
			if err := rows.Scan(&v, &c, &x.rate, &x.ts); err != nil {
				return nil, err
			}
			out[[2]string{v, c}] = x
		}
		return out, rows.Err()
	}
	want, err := fetch(r.sg)
	if err != nil {
		return fmt.Errorf("earn_rate 正本读: %w", err)
	}
	have, err := fetch(r.md)
	if err != nil {
		return fmt.Errorf("earn_rate 副本读: %w", err)
	}
	var batch [][]any
	for k, x := range want {
		if h, ok := have[k]; !ok || h.rate != x.rate || !h.ts.Equal(x.ts) {
			batch = append(batch, []any{k[0], k[1], x.rate, x.ts})
		}
	}
	return batchExec(ctx, r.md, uEarnRateMirror, batch)
}
