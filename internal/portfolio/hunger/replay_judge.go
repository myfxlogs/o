// replay_judge.go —— 复盘判词件（O-70780 棘轮拆件同 miner_draft 先例）：
// 单仓机械判据+判词集+对冲判形+强平事由集+教训候选集+对照文。
// 判据纪律：只判机械可证错（名义止盈实亏/止损超带/强平带损/对冲腿
// 归因失对/事由双缺），设计内亏损（stop 按带止损en）判 ok 不冤案。
package hunger

import "strings"

// replayVerdict 判定行（原料+判词+对照）。
type replayVerdict struct {
	replayRow
	Verdict        string  `json:"verdict"`
	NetPct         float64 `json:"net_pct"`
	HeldMin        float64 `json:"held_min"`
	Counterfactual string  `json:"counterfactual"`
}

// judgeReplay 单仓判词（机械判据——宁缺毋滥：判不出=ok 计数不入错列）。
// 判序：演练→无账→对冲腿失对→事由双缺→名义止盈实亏→止损超带→
// 强平带损→ok。net_pct=net/notional（notional≤0 按 0 计——分母缺席
// 时带类判据自然不触发，fail-safe 归 ok）。
func judgeReplay(r replayRow, stopFrac float64) replayVerdict {
	v := replayVerdict{replayRow: r,
		HeldMin: r.ClosedAt.Sub(r.OpenedAt).Minutes()}
	if r.NotionalUSD > 0 {
		v.NetPct = r.NetUSD / r.NotionalUSD
	}
	tmpl := r.Template
	switch {
	case strings.HasPrefix(tmpl, "simdrill"):
		v.Verdict = "drill"
	case r.PnlRows == 0:
		v.Verdict = "no_pnl"
	case isHedgeTmpl(tmpl, r.Direction) && r.SpotBuys != r.SpotSells:
		// 对冲族仓位：现货腿跨仓归因缺（spot_buy≠spot_sell）——净额
		// 被未配对现金流污染，先判账不判对错（pos86 实证 -24.44
		// 系 sell 腿 position_ref=NULL 所致失真）。
		v.Verdict = "hedge_unpaired"
		v.Counterfactual = "对冲族仓位盈亏判读须先配对跨腿归因——现货腿 position_ref 缺失时净额失真；重来应以配对后净额为准再判对错"
	case r.TriggerKind == "":
		v.Verdict = "no_close_reason"
		v.Counterfactual = "平仓事由双缺=复盘盲区——guard_close 与 close_kv 须全覆盖；重来应补记事由再判"
	case strings.Contains(r.TriggerKind, "take_profit") && r.NetUSD < -0.05:
		v.Verdict = "wrong_tp"
		v.Counterfactual = "止盈触发应把滑点/费用余量计入判据——名义止盈不应实亏；重来应在触发口径上浮缓冲或改单触发"
	case strings.Contains(r.TriggerKind, "stop_loss") && stopFrac > 0 &&
		r.NetUSD < -(stopFrac*r.NotionalUSD*1.3):
		v.Verdict = "wrong_sl_overband"
		v.Counterfactual = "止损应带最大滑点保护——触发即拒超带单；重来应把 stop×notional×(1+slip_bound) 作硬顶"
	case replayForced(r.TriggerKind) && r.NetUSD < -0.10*r.NotionalUSD:
		v.Verdict = "forced_loss"
		v.Counterfactual = "退役/降级/强平前应先做亏损仓处置预案——带损强平=节奏缺陷；重来应在 guard 触发前预警平仓"
	default:
		v.Verdict = "ok"
	}
	return v
}

// isHedgeTmpl 对冲族判形（template 名含 hedge∨方向=perp×现货/CFD 双腿
// 形——funding-hedge short_perp_long_spot、xvenue-carry 双向腿同判；
// dir_perp_mom 单腿 short_perp/long_perp 不触 _perp_ 中缀正确排除）。
func isHedgeTmpl(tmpl, dir string) bool {
	return strings.Contains(tmpl, "hedge") ||
		(strings.Contains(dir, "_perp_") &&
			(strings.Contains(dir, "_spot") || strings.Contains(dir, "_cfd")))
}

// replayForced 外部强平事由集判（trigger_kind ∈ guard/lifecycle 杀仓词）。
func replayForced(trigger string) bool {
	for _, k := range strings.Split(replayForcedSet, ",") {
		if trigger == k {
			return true
		}
	}
	return false
}

// replayLessonWorthy 判错/账疑→教训候选集（ok/drill/no_pnl 只计覆盖
// 不立案——no_pnl 含 dcd 类正常结算径不可一律当缺陷）。
func replayLessonWorthy(v string) bool {
	switch v {
	case "wrong_tp", "wrong_sl_overband", "forced_loss",
		"hedge_unpaired", "no_close_reason":
		return true
	}
	return false
}

// replayCounterfactual 复盘行内对照文（教训载荷同文——「该单若重来应
// 怎样」票面钦件逐字随判词）。
func replayCounterfactual(v replayVerdict) string {
	if v.Counterfactual != "" {
		return v.Counterfactual
	}
	return "判定为错/疑——按判词类对照重演应改动作"
}
