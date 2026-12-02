// onset.go —— O-52777 单次入场律（方向动量「信号=状态非事件」根修）：
// 一个信号期（同 inst+template+direction 连续满足信号条件的日棒段）只在
// 初现起一次提案、只开一仓，仓平即止——信号熄灭后重新初现才可再入。
// 名册=dirmom 评估臂产出两族；perp-trend-daily 等他族行为零变。
package lifecycle

import (
	"context"
)

// onsetEntryTmpl 单次入场律适用族名册（单源——admit 新鲜闸/fasttrack
// 新鲜判/死签放行/晋升收口/一仓律五消费面同读）。
var onsetEntryTmpl = map[string]bool{
	"dir_perp_mom": true, "mt5_dir_mom": true,
	"gold_donchian": true, // O-54600：Donchian 信号期=状态非事件——60 破起一次入场、20 反破题殁，龄键 signal_age_bars 同域
}

// structureExitTmpl 结构出场族名册（dirpaper 消费——册内族免止/盈/TTL
// 三机械闸，出场=信号翻面单径。O-54600 spec「无止损硬线靠结构出场」）。
var structureExitTmpl = map[string]bool{"gold_donchian": true}

// onsetMaxAge 新鲜阈读面（同键 research.dirmom.onset_max_age_bars——
// 与研究臂 params 同语义同源；键缺/读败按 1，fin_0301 种键）。
func (r *Runner) onsetMaxAge() int64 {
	if v, err := r.cfg.GetInt("research.dirmom.onset_max_age_bars"); err == nil && v > 0 {
		return v
	}
	return 1
}

// fresh 信号期新鲜判——龄可证∧age≤max（ageBars NULL=未知=不鲜——
// 部署前存量提案无龄载，纵深闸拦下留 fin_proposed 由陈旧径回收）。
func (x admitProp) fresh(max int64) bool {
	return x.ageKnown != nil && *x.ageKnown && x.ageBars != nil && *x.ageBars <= max
}

// onsetRetireIfClosed 一策略一仓判（O-52777 spec-12）：onset 族策略名下
// 任一 closed 仓=本信号期入场权已消费——不开仓且 Transition→retired；
// reason=该策略最近平仓的 fin_guard_close.trigger_kind 原词（出场词表
// 同集），读不到='episode_closed'。无仓行=false 照现行径开首仓。
func (r *Runner) onsetRetireIfClosed(ctx context.Context, spec OpenSpec) bool {
	if !onsetEntryTmpl[spec.Template] {
		return false
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_position
		WHERE strategy_ref=$1 AND state='closed'`, spec.StrategyRef).Scan(&n); err != nil {
		r.rej.Inc("write_err")
		return false // 读败=放行照现行径（不虚构仓史——fail-open 同票据惯例）
	}
	if n == 0 {
		return false
	}
	reason := "episode_closed"
	var trig string
	if err := r.pool.QueryRow(ctx, `SELECT gc.trigger_kind FROM fin_guard_close gc
		JOIN fin_position p ON p.id=gc.position_id
		WHERE p.strategy_ref=$1 AND p.state='closed'
		ORDER BY gc.closed_at DESC NULLS LAST, p.id DESC LIMIT 1`,
		spec.StrategyRef).Scan(&trig); err == nil && trig != "" {
		reason = trig
	}
	if terr := Transition(ctx, r.pool, spec.StrategyRef, "retired", reason, false); terr != nil {
		r.rej.Inc("write_err")
	}
	return true
}
