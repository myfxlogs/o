// persist.go —— 评估卡+提案落表面（funding/persist.go 同款写拍批内合流件）。
package dirmom

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"o/internal/platform/execfam"
	"o/internal/research/evalgate"
)

// verdictDist 拍摘要判词分布（proposed/z_weak/net_thin 三分计数——
// O-38593 观测面件，counter_signal 反侧行不入 cards 不计）。
func verdictDist(cards []card) (nProp, nZWeak, nNetThin int) {
	for _, c := range cards {
		switch {
		case c.verdict == "proposed":
			nProp++
		case c.reason == "z_weak":
			nZWeak++
		case c.reason == "net_thin":
			nNetThin++
		}
	}
	return
}

// closes 末 n 根确认棒收盘序（旧→新；不足 n 返实得数）。
func (r *Runner) closes(ctx context.Context, inst string, n int) ([]float64, time.Time, int, error) {
	rows, err := r.pool.Query(ctx, `SELECT c,ts FROM md_klines
		WHERE venue=$4 AND inst_id=$1 AND bar=$2 AND confirm
		ORDER BY ts DESC LIMIT $3`, inst, bar, n, r.venue)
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
		cl = append([]float64{c}, cl...) // 倒序→正序（PREPEND——n 小无常数忧）
	}
	return cl, last, len(cl), rows.Err()
}

// legName 方向位→腿原语名（eval.legs 证据载荷——O-35163：mt5 CFD 臂
// 腿形=cfd_long/cfd_short 模板#2074 legs 契源，okx 臂照旧 perp 形；
// direction 词沿用 long_perp/short_perp 族位约定——direction CHECK 闭集
// 已在册词，腿原语才是构型真相面）。
func (r *Runner) legName(dir string) string {
	if r.template == "mt5_dir_mom" {
		return map[string]string{"long_perp": "cfd_long", "short_perp": "cfd_short"}[dir]
	}
	return map[string]string{"long_perp": "perp_long", "short_perp": "perp_short"}[dir]
}

// writeEval 评估卡落表（upsert 自然键）+proposed 且无 open 提案/策略→提案行
// （闸后唯一提案径——fin_strategy md 侧只读副本 dedupe 同 funding persist）。
func (r *Runner) writeEval(ctx context.Context, tx pgx.Tx, inst, dir, verdict, reason string,
	c card, p Params) error {
	if verdict == "proposed" && !execfam.Has(r.template) {
		verdict, reason = "rejected", "exec_family_missing" // T-0330 前置拒同闸
	}
	// O-52777 单次入场律:onset 族 proposed 只放行「新鲜初现」——
	// 龄可证∧age≤onset_max 才起提案;不新鲜卡照落 proposed（翻面出场/
	// 信号续存判词读它,verdict 语义不动）,evidence.proposal_path 载因。
	propPath := ""
	if verdict == "proposed" && onsetEntry(r.template) {
		switch {
		case !c.ageKnown:
			propPath = "age_unknown"
		case c.age > p.onsetMax:
			propPath = "episode_not_fresh"
		}
	}
	ev, _ := json.Marshal(map[string]any{
		"z": c.z, "sigma_d": c.sigma, "mom": c.mom, "n_bars": c.bars,
		"lookback": p.Lookback, "hold_days": p.HoldDays, "persist": p.Persist,
		"friction_rt": p.FrictionRT, "net_apr": c.netAPR,
		"last_bar_ts": c.lastTs, "reason": reason,
		"signal_age_bars": c.age, "signal_age_known": c.ageKnown,
		"onset_max_age_bars": p.onsetMax, "proposal_path": propPath,
	})
	legs, _ := json.Marshal([]string{r.legName(dir)})
	// 工单#22904 指纹闸：同(inst,template,direction)最新行 verdict+net_apr
	// 未变=信念未迁→跳 INSERT 复用行 id 续提案径（判词/净额变迁仍产新版史）。
	evalID, same, err := evalgate.SameFingerprint(ctx, tx, inst, r.template, dir, verdict, c.netAPR)
	if err != nil {
		return err
	}
	if !same {
		if err := tx.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,gross_apr,net_apr,verdict,legs,evidence)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			inst, r.template, dir, c.netAPR+p.FrictionRT*365/p.HoldDays, c.netAPR,
			verdict, legs, ev).Scan(&evalID); err != nil {
			return err
		}
	}
	if verdict != "proposed" || propPath != "" {
		return nil // 拒词/龄不鲜——卡已落,提案径止于此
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
		return nil // 在挂/黑名单在册不起草（fin_venue_untradeable 滤=#15188 死案径全员义务）
	}
	_, err = tx.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,$2,$3,$4)`, evalID, inst, dir, c.netAPR)
	if err == nil {
		log.Printf("[research/dirmom] 提案落卡 %s %s z=%.2f net_apr=%.4f（paper-only 族）",
			inst, dir, c.z, c.netAPR)
	}
	return err
}

// onsetEntry 本 Runner 评估的模板是否属「单次入场律」族（O-52777）。
// 册=onsetEntryTmpl 生命周期册（lifecycle 包单源册——研究域不引 portfolio,
// 本件只收编本 Runner 的两个模板 dir_perp_mom/mt5_dir_mom,皆在册=恒真;
// 显式判=防模板面后加非 onset 族悄悄吃到新鲜律）。
func onsetEntry(tmpl string) bool {
	switch tmpl {
	case "dir_perp_mom", "mt5_dir_mom":
		return true
	}
	return false
}
