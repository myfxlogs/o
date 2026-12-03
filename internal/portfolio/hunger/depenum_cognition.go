// depenum_cognition.go —— depConfigReaders cognition 域补册（工单O-59240）：
// depenum_riskunit 同形——init 并入同包 map。
package hunger

func init() {
	// cognition.* 键域（fin_0316 种——autonomy/tripped/日 sessions/prompt/步阈五键；
	// fin_0322 增 inflight_max_* 在飞硬帽三键）
	// 读者=scripts/cognition/budget_gate.sh 统一预算闸（五类 dispatcher 唯一判径）
	//      +scripts/cognition/run.sh 在飞硬帽消费面（O-60720——读败按册定 fallback 武装）；
	// 册外登记防 config:cognition→∅ orphan 误报（键由 shell 闸读非 Go 径——册载真实消费面）。
	depConfigReaders["cognition"] = "自主LLM唤起统一预算闸+在飞硬帽消费面（scripts/cognition/budget_gate.sh+run.sh）"
}
