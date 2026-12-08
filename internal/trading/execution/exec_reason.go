package execution

import (
	"context"
	"encoding/json"

	"o/internal/platform/posreason"
)

// execReasonOf fin_execution 归因装配（O-70600R order 层原因写径）——
// reason_code/reason_kv 与 fin_position 同构双件，词表/装配全走
// posreason 单源禁第二副本：
//   - open=OpenAttribution 信号族码（fin_strategy.template_ref 原词；
//     读败/strategy 缺席=unattributed 显式占位 fail-visible 不阻钱径）
//   - close=CloseCode 判据码归一（in.Reason=guard trig.kind 透传原词；
//     空=close_unspecified 显式占位——「reason 不可空」硬界不空白）
//
// reason_kv=判据载荷：open 复用 OpenAttribution {"open":{...}} 原形；
// close={"close":{trigger_kind 原词,decision_id}}——与 position 平侧
// 键域同构可聚类。
func execReasonOf(ctx context.Context, q posreason.Querier, in Intent) (string, json.RawMessage) {
	if in.Kind == "close" {
		code := posreason.CloseCode(in.Reason)
		if code == "" {
			code = "close_unspecified"
		}
		raw, _ := json.Marshal(map[string]any{"close": map[string]any{
			"trigger_kind": in.Reason, "decision_id": in.DecisionID,
			"strategy_ref": in.StrategyRef, "inst_id": in.InstID}})
		return code, raw
	}
	code, kv, err := posreason.OpenAttribution(ctx, q, in.StrategyRef, in.DecisionID,
		map[string]any{"op": "exec_open", "inst_id": in.InstID})
	if err != nil {
		code = "unattributed"
		kv = map[string]any{"open": map[string]any{
			"op": "exec_open", "decision_id": in.DecisionID,
			"strategy_ref": in.StrategyRef, "inst_id": in.InstID, "err": err.Error()}}
	}
	raw, _ := json.Marshal(kv)
	return code, raw
}
