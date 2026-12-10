package guard

import (
	"context"
	"time"

	"o/internal/platform/legset"
)

// captureCloseMark 决策时点 mark 捕获（O-99830 预审三纠 CTO 02:32——
// 必须在 ExecuteClose/ExecuteEmergency **前**调用：markClosed 期读到的
// 是成交后现值非决策基准，滑点语义即假）。tend 在闸+定量全过、
// intent 即发点捕；emergencyExit 在末路 spec 定稿后捕。读败/无行=
// 显式 close_decision_mark_px=null+missing=true 不虚构。facts 键
// 由 markClosed→CloseKV/ops_decision payload 双面透传，本件只管捕获。
func (w *Warden) captureCloseMark(ctx context.Context, p posRow, trig *closeTrig) {
	if trig.facts == nil {
		trig.facts = map[string]any{}
	}
	// legset.MarkPx 单源（ticks 中价∪mark_index 双源就近，venue=""
	// inst 直配同 dirtrig 径——p.inst=本仓腿 inst）。
	if mpx, mts, msrc, ok := legset.MarkPx(ctx, w.pool, "", p.inst); ok {
		trig.facts["close_decision_mark_px"] = mpx
		trig.facts["close_decision_mark_ts"] = mts.UTC().Format(time.RFC3339)
		trig.facts["close_decision_mark_src"] = msrc
	} else {
		trig.facts["close_decision_mark_px"] = nil
		trig.facts["close_decision_mark_missing"] = true
	}
}

// enrichCloseFacts 平仓归因补链装配（O-99830 追加验收 CTO 02:20+02:29
// 预审二纠）——markClosed 单点调用覆盖全平仓径：
// ①retire_reason=fin_strategy_transition 最新 retired 行原词透传
//
//	（invalid_entry_expired_proposal 等判据码机器可读，strategy_retired
//	触发词不再是归因终点）；
//
// ②价基准按仓 inst 过滤的 qty 加权 vwap——同 inst 多腿部分成交按
//
//	qty_base∥sz 加权（同 inst 同单位合约数与基数成正比=加权等价；
//	跨 inst 不混算——p.inst 过滤天然分仓，spot/perp 腿各自成基）。
//	vwap=成交事实（fill 价）markClosed 期读=正确时点；决策时点 mark
//	归 captureCloseMark 前置捕获不在此重读。facts 平铺进
//	reason_kv.close 与 ops_decision payload 双面同见；缺位不虚构。
func (w *Warden) enrichCloseFacts(ctx context.Context, p posRow, closeExecID int64, trig *closeTrig) {
	if trig.facts == nil {
		trig.facts = map[string]any{}
	}
	if rs := w.stratRetireReason(ctx, p.stratRef); rs != "" {
		trig.facts["retire_reason"] = rs
	}
	if px, n := w.legPxVwap(ctx, p.execID, p.inst); n > 0 {
		trig.facts["entry_px_vwap"], trig.facts["entry_px_legs"] = px, n
	}
	if px, n := w.legPxVwap(ctx, closeExecID, p.inst); n > 0 {
		trig.facts["close_px_vwap"], trig.facts["close_px_legs"] = px, n
	}
}

// stratRetireReason 策略最近退役判据原词（O-99830 追加验收——
// fin_strategy_transition to_state='retired' 最新行 reason；
// invalid_entry_expired_proposal/armed_ttl_expired 等判据码机器可读
// 透传进 close 归因。无退役行/读败=""——调用侧缺位不虚构）。
func (w *Warden) stratRetireReason(ctx context.Context, stratRef int64) string {
	if stratRef <= 0 {
		return ""
	}
	var r string
	if err := w.pool.QueryRow(ctx, `SELECT COALESCE(reason,'')
		FROM fin_strategy_transition
		WHERE strategy_id=$1 AND to_state='retired'
		ORDER BY id DESC LIMIT 1`, stratRef).Scan(&r); err != nil {
		return ""
	}
	return r
}

// legPxVwap exec×inst 的 filled 腿成交价 qty 加权 vwap（O-99830——
// 权重=qty_base 优先∥sz 兜底：同 inst 内合约数与基数数量成正比
// （固定合约面值）故 sz 加权与基数加权等价；qty_base 全缺回退 sz，
// 两缺=等权。inst_id 过滤=跨腿不混算。零腿/全 NULL px=(0,0) 缺位）。
func (w *Warden) legPxVwap(ctx context.Context, execID int64, instID string) (float64, int) {
	if execID <= 0 || instID == "" {
		return 0, 0
	}
	var px *float64
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT (sum(px::float8*w)/NULLIF(sum(w),0))::float8, count(*)
		FROM (SELECT px, COALESCE(NULLIF(qty_base::float8,0), NULLIF(sz::float8,0), 1) AS w
		      FROM fin_order_leg
		      WHERE execution_id=$1 AND inst_id=$2 AND state='filled' AND px IS NOT NULL) t`,
		execID, instID).Scan(&px, &n); err != nil || px == nil || n == 0 {
		return 0, 0
	}
	return *px, n
}
