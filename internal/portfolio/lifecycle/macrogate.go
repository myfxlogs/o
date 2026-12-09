package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// macroEventGate 宏观爆点判词（O-99585 精确窗切换）：
// 三态裁决——①md_macro_event_ts（O-99178 影子层转正、projector 桥接
// SG 可读）kind∈{fomc,cpi/nfp} 闭集 event_ts±120min∋now → 拦（精确窗）；
// ②无命中且今日（UTC）被精确层完备覆盖（非 day| 行在册∧无未定时行）
// → 放行（窗外真空档——日粒度全日封的精度病灶根修面）；
// ③其余一律退回 md_macro_event 日粒度全日 fail-closed——event_ts
// NULL/源缺/桥断/表缺一律不猜时刻（COS 授权边界④）。
// 历空=放行不虚构（开仓非 fail-closed 域——日粒度兜底仍在）。
func (r *Runner) macroEventGate(ctx context.Context) (bool, string) {
	if ok, why, decided := r.macroPreciseVerdict(ctx); decided {
		return ok, why
	}
	var kind, title string
	var ev time.Time
	err := r.pool.QueryRow(ctx, `SELECT kind,title,event_date FROM md_macro_event
		WHERE event_date=current_date ORDER BY event_date LIMIT 1`).Scan(&kind, &title, &ev)
	if err != nil {
		return true, "当日无爆点事件（或历缺——放行不虚构）"
	}
	return false, fmt.Sprintf("宏观爆点日（%s %s@%s——事件日延开）", kind, title, ev.Format("01-02"))
}

// macroPreciseVerdict 精确层三态裁决：decided=false=退回日粒度。
// 裁决只在「精确层可测且今日覆盖完备」时成立——查询败/无覆盖一律
// decided=false 由调用方落日粒度（fail-closed 单向）。
func (r *Runner) macroPreciseVerdict(ctx context.Context) (ok bool, why string, decided bool) {
	var kind, title string
	var ets time.Time
	err := r.pool.QueryRow(ctx, `SELECT kind,title,event_ts FROM md_macro_event_ts
		WHERE kind IN ('fomc','cpi','nfp') AND event_ts IS NOT NULL
		  AND event_ts >= now() - interval '120 minutes'
		  AND event_ts <= now() + interval '120 minutes'
		ORDER BY event_ts LIMIT 1`).Scan(&kind, &title, &ets)
	if err == nil {
		return false, fmt.Sprintf("宏观爆点精确窗（%s %s@%s±120min UTC——事件窗内延开）",
			kind, title, ets.UTC().Format("01-02 15:04")), true
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, "", false // 桥断/表缺——不可测 fail-closed 退日粒度
	}
	// 无窗命中——今日覆盖完备性：非 day| 行>0（ffcal 实事件在册）
	// ∧ 今日无 event_ts NULL 未定时行（All Day/Tentative=时刻不可知
	// 必须全日兜底）。day| 种子占位行不参判——与 ffcal 精确行共存
	// 不互夺（md_1120 设计），其 NULL 是「只有日期」非「时刻未知」。
	var preciseN, untimedN int
	err = r.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE event_ts IS NOT NULL) AS precise_n,
		count(*) FILTER (WHERE event_ts IS NULL
			AND src_date ~ '^\d{2}-\d{2}-\d{4}$'
			AND to_date(src_date,'MM-DD-YYYY') = (now() AT TIME ZONE 'UTC')::date) AS untimed_n
		FROM md_macro_event_ts
		WHERE kind IN ('fomc','cpi','nfp') AND event_key NOT LIKE 'day|%'
		  AND ((event_ts IS NOT NULL
		        AND (event_ts AT TIME ZONE 'UTC')::date = (now() AT TIME ZONE 'UTC')::date)
		       OR event_ts IS NULL)`).Scan(&preciseN, &untimedN)
	if err != nil || preciseN == 0 || untimedN > 0 {
		return false, "", false // 源缺/未定时行/查询败——退日粒度
	}
	return true, "宏观爆点精确窗外（今日事件时刻在册——窗外交付放行）", true
}
