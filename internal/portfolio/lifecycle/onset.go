// onset.go —— O-52777 单次入场律（方向动量「信号=状态非事件」根修）：
// 一个信号期（同 inst+template+direction 连续满足信号条件的日棒段）只在
// 初现起一次提案、只开一仓，仓平即止——信号熄灭后重新初现才可再入。
// 名册=dirmom 评估臂产出两族；perp-trend-daily 等他族行为零变。
package lifecycle

import (
	"context"
	"time"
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

// onsetEpisodeStart 信号期起算锚（O-70860）：最新 eval 行 ts 为证据
// 时基——episode_start=eval.ts-(age-1)*24h（age=信号连续存续日棒数，
// 全 onset 族 bar='1D' 同域）。锚 eval.ts 非 now：eval 滞后/同棒内
// 前驱开-平-重铸链（eval.ts<opened_at<now）仍被窗内捕获；age=1=本棒
// 初现——eval.ts 前仓史属旧期不抑（信号熄灭重初现=新 episode 入场权
// 未消费）；age≥2=跨棒连续——窗内同键 opened_at 仓=本 episode 入场权
// 已消费。age=0=信号不成立→未来空窗=零抑（信号死 entryCondition 另闸
// 不越权）。龄不可证（无 eval 行/known=false/age NULL）=episode 边界
// 不可证——调用侧回落 strategy_ref 旧径（fail-open 同票据惯例）。
func (r *Runner) onsetEpisodeStart(ctx context.Context, spec OpenSpec) *time.Time {
	var evTs time.Time
	var age *int64
	var known bool
	if err := r.pool.QueryRow(ctx, `SELECT e.ts,(e.evidence->>'signal_age_bars')::bigint,
		COALESCE((e.evidence->>'signal_age_known')::boolean,false)
		FROM fin_opp_eval e
		WHERE e.inst_id=$1 AND e.template=$2 AND e.direction=$3
		ORDER BY e.ts DESC LIMIT 1`,
		spec.InstID, spec.Template, spec.Direction).Scan(&evTs, &age, &known); err != nil ||
		!known || age == nil {
		return nil
	}
	start := evTs.Add(-time.Duration(*age-1) * 24 * time.Hour)
	return &start
}

// onsetRetireIfClosed 一策略一仓判（O-52777 spec-12）+episode 键级化
// （O-70860 升件91460）：onset 族策略名下任一 closed 仓=本信号期入场权
// 已消费——不开仓且 Transition→retired；reason=最近平仓的
// fin_guard_close.trigger_kind 原词（出场词表同集），读不到=
// 'episode_closed'。无仓行=false 照现行径开首仓。
// 键级语义：同 venue+inst+template+direction 信号键的 closed 仓且
// opened_at 落本 episode 窗内=入场权已被前驱消费（跨策略名义穿透
// 根修——S1 退役新铸 S2 同键撞 ON CONFLICT 部分索引对 retired 行
// 失效开第二仓，BREV/CSCO 22h 三连 dd_30d 实证）；strategy_ref 自身
// closed 仓=老语义恒抑（不受 episode 界影响）。
func (r *Runner) onsetRetireIfClosed(ctx context.Context, spec OpenSpec) bool {
	if !onsetEntryTmpl[spec.Template] {
		return false
	}
	start := r.onsetEpisodeStart(ctx, spec)
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_position p
		LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.state='closed' AND (
			p.strategy_ref=$1
			OR ($4::timestamptz IS NOT NULL
				AND s.venue=$2 AND s.inst_id=$3 AND s.template_ref=$5 AND s.direction=$6
				AND p.opened_at>=$4))`,
		spec.StrategyRef, spec.Venue, spec.InstID, start,
		spec.Template, spec.Direction).Scan(&n); err != nil {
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
		LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.state='closed' AND (
			p.strategy_ref=$1
			OR ($4::timestamptz IS NOT NULL
				AND s.venue=$2 AND s.inst_id=$3 AND s.template_ref=$5 AND s.direction=$6
				AND p.opened_at>=$4))
		ORDER BY gc.closed_at DESC NULLS LAST, p.id DESC LIMIT 1`,
		spec.StrategyRef, spec.Venue, spec.InstID, start,
		spec.Template, spec.Direction).Scan(&trig); err == nil && trig != "" {
		reason = trig
	}
	if terr := Transition(ctx, r.pool, spec.StrategyRef, "retired", reason, false); terr != nil {
		r.rej.Inc("write_err")
	}
	return true
}
