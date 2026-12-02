// persist.go —— 评估卡+提案落表面（dirtrend/funding 同款写拍批内合流件；
// venue 列硬绑 xmglobal——inst 只从 cfg 宇宙出）。
package goldtr

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"o/internal/platform/execfam"
	"o/internal/research/evalgate"
)

// closes 末 n 根确认棒收盘序（旧→新；不足 n 返实得数）。
func (r *Runner) closes(ctx context.Context, inst string, n int) ([]float64, time.Time, int, error) {
	rows, err := r.pool.Query(ctx, `SELECT c,ts FROM md_klines
		WHERE venue=$1 AND inst_id=$2 AND bar=$3 AND confirm
		ORDER BY ts DESC LIMIT $4`, r.venue, inst, bar, n)
	if err != nil {
		return nil, time.Time{}, 0, err
	}
	defer rows.Close()
	var cl []float64
	var last time.Time
	first := true
	for rows.Next() {
		var c float64
		var ts time.Time
		if err := rows.Scan(&c, &ts); err != nil {
			return nil, time.Time{}, 0, err
		}
		if first {
			last, first = ts, false
		}
		cl = append([]float64{c}, cl...)
	}
	return cl, last, len(cl), rows.Err()
}

// writeEval 评估卡落表（upsert 自然键）+proposed 且无 open 提案/策略→提案行。
func (r *Runner) writeEval(ctx context.Context, tx pgx.Tx, inst, dir, verdict, reason string,
	c card, p Params) error {
	if verdict == "proposed" && !execfam.Has(Template) {
		verdict, reason = "rejected", "exec_family_missing"
	}
	ev, _ := json.Marshal(map[string]any{
		"signal": c.sig, "n_samples": c.n, "wins": c.wins,
		"p_hat": c.phat, "lb": c.lb, "winrate_lb": p.WinrateLB,
		"min_signal_samples": p.MinSamples,
		"sigma_d":            c.sigmaD, "sigma_ann": c.sigmaAnn,
		"e_d": c.eD, "mean_hold": c.meanHold,
		"gross_apr": c.grossAPR, "net_apr": c.netAPR,
		"entry_lookback": p.EntryLB, "exit_lookback": p.ExitLB,
		"entry_hi": c.entryHi, "entry_lo": c.entryLo,
		"exit_hi": c.exitHi, "exit_lo": c.exitLo,
		"hold_days": p.HoldDays, "friction_rt": p.FrictionRT,
		"n_bars": c.bars, "last_bar_ts": c.lastTs, "reason": reason,
		// O-52777 onset 龄键域同构——Donchian 信号期龄=距入场破棒数，
		// admission 新鲜闸/一仓律五消费面同读无需另行册。
		"signal_age_bars": c.age, "signal_age_known": c.age >= 0,
		"onset_max_age_bars": 1, "proposal_path": "onset",
	})
	legs, _ := json.Marshal([]string{map[string]string{
		"long_perp": "cfd_long", "short_perp": "cfd_short"}[dir]})
	evalID, same, err := evalgate.SameFingerprint(ctx, tx, inst, Template, dir, verdict, c.netAPR)
	if err != nil {
		return err
	}
	if !same {
		if err := tx.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,gross_apr,net_apr,verdict,legs,evidence)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			inst, Template, dir, c.grossAPR, c.netAPR,
			verdict, legs, ev).Scan(&evalID); err != nil {
			return err
		}
	}
	if verdict != "proposed" {
		return nil
	}
	var open int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM fin_proposal
		WHERE inst_id=$1 AND direction=$2 AND state IN ('fin_proposed','fin_armed'))
		+ (SELECT count(*) FROM fin_strategy
		WHERE inst_id=$1 AND direction=$2 AND state<>'retired')
		+ (SELECT count(*) FROM fin_venue_untradeable WHERE inst_id=$1)`,
		inst, dir).Scan(&open); err != nil {
		return err
	}
	if open > 0 {
		return nil // 在挂/黑名单在册不起草
	}
	_, err = tx.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,$2,$3,$4)`, evalID, inst, dir, c.netAPR)
	if err == nil {
		log.Printf("[research/goldtr] 提案落卡 %s %s n=%d lb=%.3f net_apr=%.4f age=%d（paper-only 族）",
			inst, dir, c.n, c.lb, c.netAPR, c.age)
	}
	return err
}
