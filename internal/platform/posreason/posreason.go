// Package posreason —— fin_position 归因码词表+载荷装配单源（O-70530
// 订单归因落账——业主令2026-12-07「开平仓须留理由」机读结构化面）。
// 语义分治：reason_code=业务归因码（开仓=信号族码 template_ref 原词；
// 平仓=判据码规范化词表——原始 trigger_kind 留 reason_kv.trigger_kind
// 审计轨）；trigger_verdict=机械异常码面（postmortem 判词）两轴不混。
// 消费面：cmd/core host_face→dashboardv1 直取；hunger 矿工订单归因
// 扫描源同码聚类≥3 升件。纯叶包——词表/装配零业务依赖，guard/
// execution/dcdexec/cmd-core 同消费禁第二副本漂移。
package posreason

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

// Querier 读缝（pgxpool.Pool/pgx.Tx 同构——非事务与嵌事务装配同口）。
type Querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// CloseCode 平仓事由→规范化判据码（guard trigger_kind 原词归一——
// dir_* 前缀=方向族实现细节非业务判据，聚类键须同族同码；未映射原词
// 直通=新判据码零迁移可见，fail-visible 不吞）。
func CloseCode(kind string) string {
	switch kind {
	case "dir_stop_loss":
		return "stop_loss"
	case "dir_take_profit":
		return "take_profit"
	case "dir_signal_flip":
		return "signal_flip"
	case "dir_ttl", "max_hold":
		return "ttl_guard"
	case "funding_flip", "funding_flip_preempt":
		return "funding_flip" // preempt=预测侧前置同判据族（kv 留原词）
	case "dd_30d", "dir_loss_breaker":
		return "breaker"
	default:
		return kind // delta_drift/strategy_degraded/strategy_retired/emergency_exit 等原词=判据码
	}
}

// MarginCode margin 平仓序事由→判据码（marginCloseLoan reason 实参集：
// strategy_dead=策略死仓随亡/ratio_kill:*=抵押比熔断/flatten_retry=平仓序
// 重试续成——重试不知原判据如实归 repay 族，原判据词不虚构）。
func MarginCode(reason string) string {
	switch {
	case reason == "strategy_dead":
		return "strategy_dead"
	case len(reason) >= 10 && reason[:10] == "ratio_kill":
		return "ratio_kill"
	case reason == "flatten_retry":
		return "margin_repay"
	default:
		return "margin_close"
	}
}

// OpenAttribution 开仓归因装配——reason_code=信号族码（fin_strategy.
// template_ref 原词，execfam 册族码同源；strategy 缺席/读败=unattributed
// fail-visible 不猜），reason_kv={"open":{...}}——信号源+入场判据
// （template/direction/venue/proposal_ref/hypothesis_ref/decision_id=
// 风闸令 fin_risk_decision.id；extra=调用侧补充判据件平铺）。
// 读败=error 上抛——归因缺=仓照开（记忆面不阻钱径同 decision.Write 律），
// 调用面降级 unattributed+kv.err 留痕。
func OpenAttribution(ctx context.Context, q Querier, strategyRef, decisionID int64,
	extra map[string]any) (string, map[string]any, error) {
	open := map[string]any{"decision_id": decisionID}
	for k, v := range extra {
		open[k] = v
	}
	code := "unattributed"
	if strategyRef > 0 {
		var tmpl, dir, ven string
		var propRef, hypRef *int64
		err := q.QueryRow(ctx, `SELECT template_ref,direction,venue,proposal_ref,hypothesis_ref
			FROM fin_strategy WHERE id=$1`, strategyRef).
			Scan(&tmpl, &dir, &ven, &propRef, &hypRef)
		if err != nil {
			open["strategy_lookup_err"] = err.Error()
			return code, map[string]any{"open": open}, err
		}
		code = tmpl
		open["template"] = tmpl
		open["direction"] = dir
		open["venue"] = ven
		if propRef != nil {
			open["proposal_ref"] = *propRef
		}
		if hypRef != nil {
			open["hypothesis_ref"] = *hypRef
		}
	}
	open["code"] = code
	return code, map[string]any{"open": open}, nil
}

// WithDecisionEvidence O-99830 决策时点证据快照并入仓归因载荷——
// reason_kv.decision_evidence=<快照 map>（lifecycle decidev 组装经
// OpenSpec/Intent/dcdexec.Spec 透传）。快照空/坏 JSON=不并入不阻
// （归因面不阻律——决策证据缺=仓照开，同 OpenAttribution 律）。
func WithDecisionEvidence(akv map[string]any, snap json.RawMessage) {
	if len(snap) == 0 {
		return
	}
	var m map[string]any
	if json.Unmarshal(snap, &m) != nil || m == nil {
		return
	}
	akv["decision_evidence"] = m
}

// CloseKV 平仓归因载荷 {"close":{...}}——判据码+原始 trigger_kind+
// 人读判据串+facts 关键数值平铺（触发价/浮亏bps/信号值/费率等——键冲突
// 由调用侧 facts 键空间保证，实测词表无 reserved 键撞）+决策拍id
// （ops_decision.id——0=记忆写败缺位如实）+close_exec_id+actor。
func CloseKV(code, rawKind, reason string, facts map[string]any,
	decisionID, closeExecID int64, actor string) map[string]any {
	c := map[string]any{
		"code":          code,
		"trigger_kind":  rawKind,
		"reason":        reason,
		"decision_id":   decisionID,
		"close_exec_id": closeExecID,
		"actor":         actor,
	}
	for k, v := range facts {
		c[k] = v
	}
	return map[string]any{"close": c}
}
