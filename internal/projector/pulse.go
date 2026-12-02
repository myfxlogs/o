// pulse.go —— eval 活动脉冲桥（T-0485）：md 正本 fin_opp_eval per-template
// 聚合（谓词城外全量面）→SG md_eval_pulse 同键 upsert。rejected-only 族
// 镜像谓词下结构性恒零（D-0030 §三承重墙不动），SG 消费面（族沉默探针/
// eval_zero 量表/eval 段灯）活性判据改读本表——脉冲行新鲜=活、陈旧=真死。
// 量级=模板数（~10 行）。写域=projector 现径（SG 镜像写面），零新开写权。
package projector

import (
	"context"
	"fmt"
	"time"
)

const qEvalPulse = `SELECT template, max(ts), count(DISTINCT (inst_id,direction)) FILTER (WHERE ts>now()-interval '24 hours')
	FROM fin_opp_eval GROUP BY template`

const uEvalPulse = `INSERT INTO md_eval_pulse(template,last_eval_ts,eval_n_24h,refreshed_at)
	VALUES($1,$2,$3,now())
	ON CONFLICT (template) DO UPDATE SET last_eval_ts=EXCLUDED.last_eval_ts,
		eval_n_24h=EXCLUDED.eval_n_24h, refreshed_at=EXCLUDED.refreshed_at`

const qEvalBeat = `SELECT template, max(last_scan_ts) FROM md_eval_beat GROUP BY template`

const uEvalPulseScan = `UPDATE md_eval_pulse SET last_scan_ts=$2, refreshed_at=now() WHERE template=$1`

// refreshEvalPulse 脉冲聚合写（eval 拍尾+活性对账两径顺带——eval 链死期
// ev_eval 无帧，对账 10min 期界兜底保 eval_n_24h/真死语义不漂）。
// O-54603：同拍桥臂扫描活性脉搏（md_eval_beat→last_scan_ts）——
// 指纹闸下 last_eval_ts=版本史插入新鲜度合法冻结，活性判据改读
// last_scan_ts；表缺席（md 迁移未落滚动窗）跳过不炸 eval 面。
func (r *Runner) refreshEvalPulse(ctx context.Context) error {
	rows, err := r.md.Query(ctx, qEvalPulse)
	if err != nil {
		return fmt.Errorf("eval 脉冲聚合: %w", err)
	}
	defer rows.Close()
	var batch [][]any
	for rows.Next() {
		var template string
		var last time.Time
		var n int
		if err := rows.Scan(&template, &last, &n); err != nil {
			return err
		}
		batch = append(batch, []any{template, last, n})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := batchExec(ctx, r.sg, uEvalPulse, batch); err != nil {
		return err
	}
	return r.bridgeEvalBeat(ctx)
}

// bridgeEvalBeat 扫描脉搏桥写（md_eval_beat→md_eval_pulse.last_scan_ts）。
// 只 UPDATE 已有脉冲行——beat-only 模板（零 eval 史）不产 pulse 行
// （last_eval_ts NOT NULL 语义不动；enabled 模板皆有 eval 史覆盖）。
func (r *Runner) bridgeEvalBeat(ctx context.Context) error {
	var ok bool
	if err := r.md.QueryRow(ctx, `SELECT to_regclass('md_eval_beat') IS NOT NULL`).Scan(&ok); err != nil || !ok {
		return err // 表缺席=迁移未落——跳过不炸（nil err=静默让位）
	}
	rows, err := r.md.Query(ctx, qEvalBeat)
	if err != nil {
		return fmt.Errorf("eval 脉搏聚合: %w", err)
	}
	defer rows.Close()
	var batch [][]any
	for rows.Next() {
		var template string
		var last time.Time
		if err := rows.Scan(&template, &last); err != nil {
			return err
		}
		batch = append(batch, []any{template, last})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return batchExec(ctx, r.sg, uEvalPulseScan, batch)
}
