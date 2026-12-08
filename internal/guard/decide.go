// decide.go —— 平仓触发判序+决策记忆写件（T-0415 自 guard.go/facts.go 拆立：
// evaluate 携判据+实况（reason 人读串+facts 机读载荷）供 tend/markClosed；
// 平仓决策行=红桩①钦定件——「为什么平」从此可问）。
package guard

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"time"

	"o/internal/platform/decision"
	"o/internal/platform/execfam"
)

// closeTrig 平仓触发件（kind=触发词留痕沿用；reason=触发判据+实况人读串；
// facts=机读载荷并入 ops_decision.payload）。
type closeTrig struct {
	kind   string
	reason string
	facts  map[string]any
}

// evaluate 触发判序（单仓单触发，先到先平）：funding 翻面→delta 漂移→持仓超龄
// →策略降级/退役联动。判据键缺=fail-closed 跳过+计数；事实行缺=计数不误判。
func (w *Warden) evaluate(ctx context.Context, p posRow, legs legSet) closeTrig {
	// ① funding 翻面：只对 funding_flip 适用族（execfam 单源——纯收租命题）
	// 生效。dir 方向族 funding 是持仓成本非命题本体，翻面不单独硬平。
	if p.stratTmpl == "" {
		w.rej.Inc("facts_missing")
		w.note("facts_missing:funding_flip_domain", fmt.Sprintf("仓 %d 策略模板缺——funding_flip 域不可证跳过", p.id))
	} else if !execfam.FundingFlip(p.stratTmpl) {
		// 域外族跳判（方向/basis/DCD 等）——费用归记账与族自带出场判据。
	} else if flipBps, err := w.getF("guard.flip_bps"); err != nil {
		w.rej.Inc("missing_param")
		w.note("missing_param:flip", fmt.Sprintf("仓 %d guard.flip_bps 读败——判据链跳过: %v", p.id, err))
	} else if rate, ok := w.latestFunding(ctx, p.inst); !ok {
		w.rej.Inc("facts_missing")
		w.note("facts_missing:funding", fmt.Sprintf("仓 %d 无 funding 事实行——翻面判据跳过", p.id))
	} else if sign, ok := perpSign(legs, p.inst); !ok {
		w.rej.Inc("leg_anomaly")
		w.note("leg_anomaly:perpSign", fmt.Sprintf("仓 %d perp 侧不可辨——翻面判据跳过", p.id))
	} else if rate*sign < 0 && math.Abs(rate)*10000 > flipBps {
		return closeTrig{kind: "funding_flip",
			reason: fmt.Sprintf("funding_flip：latest=%.6f×sign=%.0f |率|%.1fbps>flip_bps=%.0f",
				rate, sign, math.Abs(rate)*10000, flipBps),
			facts: map[string]any{"funding_rate": rate, "perp_sign": sign, "flip_bps": flipBps}}
	} else if nr, ok := w.nextFunding(ctx, p.inst); ok && nr*sign < 0 && math.Abs(nr)*10000 > flipBps {
		return closeTrig{kind: "funding_flip_preempt", // T-0084：预测负值前置平——不等实收先交一刀
			reason: fmt.Sprintf("funding_flip_preempt：next=%.6f×sign=%.0f |率|%.1fbps>flip_bps=%.0f",
				nr, sign, math.Abs(nr)*10000, flipBps),
			facts: map[string]any{"next_funding_rate": nr, "perp_sign": sign, "flip_bps": flipBps}}
	}
	// ② delta 漂移（O-70650 腿量口径根修）：漂移=腿量失衡——venue 现读
	// vs 台账期望 base 币量差分 |relLossA−relLossB|（driftqty.go——价格/
	// 基差噪声结构性零入量；旧 notionalNow 名义现价口径=基差波动表：
	// #293-295 收租仓 <15min 三连处决实证废）。判死链=driftKill：
	// 开仓基线播种→band_eff=max(hedge_band,mult×|基线|)→幼仓宽赦→
	// 滞回确认（不可逆证据同 79253 哲学）。基线=NULL=首拍实算落列零杀。
	if bandBps, err := w.getF("exec.hedge_band_bps"); err != nil {
		w.rej.Inc("missing_param")
		w.note("missing_param:band", fmt.Sprintf("仓 %d exec.hedge_band_bps 读败——漂移判据链跳过: %v", p.id, err))
	} else if legs.single { // 棒5c：单腿方向位跳漂移判不计畸形（方向位的停/盈/TTL/翻面判在 dirTrig 件）
	} else if legs.one {
		w.rej.Inc("leg_anomaly")
		w.note("leg_anomaly:legs", fmt.Sprintf("仓 %d 腿形态异常——漂移判据链跳过", p.id))
	} else if d, ok := w.driftEval(ctx, legs); !ok {
		w.rej.Inc("facts_missing")
		w.note("facts_missing:drift_venue", fmt.Sprintf("仓 %d 腿量漂移面不可判（venue 现读/簿记期望缺）——漂移判据跳过", p.id))
	} else if w.driftKill(ctx, p.id, p.opened, d.diffBps, bandBps) {
		return closeTrig{kind: "delta_drift",
			reason: fmt.Sprintf("delta_drift：腿量失衡差分=%.1fbps band_eff≥%.0fbps（relLoss A=%.1f%% B=%.1f%%——venue现读vs台账期望base量；幼仓宽赦+滞回确认过）",
				d.diffBps, bandBps, d.relLossA*100, d.relLossB*100),
			facts: map[string]any{"diff_bps": d.diffBps, "band_bps": bandBps,
				"rel_loss_a": d.relLossA, "rel_loss_b": d.relLossB,
				"book_a": d.bookA, "book_b": d.bookB, "venue_a": d.venueA, "venue_b": d.venueB,
				"key_a": d.keyA.inst + "@" + d.keyA.venue, "key_b": d.keyB.inst + "@" + d.keyB.venue}}
	}
	// ②.5 方向族单腿位出场判（棒5c——停/盈/TTL/翻面 dirTrig；判据键与
	// paper 径同源 lifecycle.dir.*）。mark/entry 缺陈=让位不虚构。
	if legs.single {
		if t := w.dirTrig(ctx, p, legs); t.kind != "" {
			return t
		}
	}
	// ③ 持仓超龄：age > guard.max_hold_hours（T-0111：收益失效判——live 且
	// trailing 24h 实收 funding>0 的仓免超龄闸；无收入仓保留年龄闸——僵尸
	// 杀手机制不丢，盈利 carry 仓不再制度性误杀）。
	if maxH, err := w.getF("guard.max_hold_hours"); err != nil {
		w.rej.Inc("missing_param")
		w.note("missing_param:maxhold", fmt.Sprintf("仓 %d guard.max_hold_hours 读败——超龄判据跳过: %v", p.id, err))
	} else if age := time.Since(p.opened).Hours(); age > maxH {
		if legs.zero {
			// O-41392：零腿产品形（DCD/结构品——venue 到期结算径在案）纯时龄
			// 判据空转——判「该平」恒不可达（无腿可反向），TTL 判词不适用。
			w.note("ttl_product_skip", fmt.Sprintf("仓 %d 零腿产品形超龄（age=%.1fh>max_hold_hours=%.0f）——TTL 判词不适用，到期结算径在案", p.id, age, maxH))
		} else if w.trailingIncomePositive(ctx, p.id) {
			w.note("max_hold_exempt", fmt.Sprintf("仓 %d 超龄但 trailing 24h 实收>0——收益失效判豁免", p.id))
		} else {
			return closeTrig{kind: "max_hold",
				reason: fmt.Sprintf("max_hold：age=%.1fh>max_hold_hours=%.0f（trailing 24h 实收≤0 无豁免）", age, maxH),
				facts:  map[string]any{"age_hours": age, "max_hold_hours": maxH}}
		}
	}
	// ④ 策略降级/退役联动（状态机事实直读，无键面——degraded/retired 必平）。
	switch p.stratState {
	case "degraded":
		return closeTrig{kind: "strategy_degraded",
			reason: "strategy_degraded：策略降级联动必平",
			facts:  map[string]any{"strategy_state": p.stratState, "strategy_ref": p.stratRef}}
	case "retired":
		return closeTrig{kind: "strategy_retired",
			reason: "strategy_retired：策略退役联动必平",
			facts:  map[string]any{"strategy_state": p.stratState, "strategy_ref": p.stratRef}}
	}
	w.note("no_trigger", fmt.Sprintf("仓 %d 全判据无触发——无触发也是决策（可观测）", p.id))
	return closeTrig{}
}

// writeCloseDecision 平仓决策记忆行（红桩①钦定件——态迁提交后调用：
// 触发判据+实况（reason）+实现的vs期望的（payload expected_net_apr/
// realized_usd/expected_carry_usd）；记忆写不阻钱径——写败升件自报非
// 回滚已平事实）。
func (w *Warden) writeCloseDecision(ctx context.Context, p posRow, closeExecID int64, trig closeTrig) {
	refID := fmt.Sprintf("position#%d", p.id)
	if p.stratRef > 0 {
		refID = strconv.FormatInt(p.stratRef, 10)
	}
	payload := map[string]any{
		"position_id": p.id, "strategy_ref": p.stratRef, "trigger": trig.kind,
		"close_exec_id": closeExecID, "inst_id": p.inst, "notional_usd": p.notional,
		"opened_at": p.opened.UTC().Format(time.RFC3339), "age_hours": time.Since(p.opened).Hours()}
	for k, v := range trig.facts {
		payload[k] = v
	}
	for k, v := range decision.MoneyFacts(ctx, w.pool, p.stratRef, p.id) {
		payload[k] = v
	}
	if exp, ok := payload["expected_net_apr"].(*float64); ok && exp != nil {
		payload["expected_carry_usd"] = *exp * p.notional * time.Since(p.opened).Hours() / 8760
	}
	decID := decision.WriteEscID(ctx, w.pool, decision.Row{
		Domain: "fin", Actor: "guard", RefID: refID,
		Action: "close", Reason: trig.reason, Payload: payload})
	// O-70530：决策拍id 回补仓位归因载荷（reason_kv.close.decision_id——
	// markClosed tx 先落码后补拍，记忆写败 decID=0 跳过不虚构）。
	if decID > 0 {
		if _, err := w.pool.Exec(ctx, `UPDATE fin_position
			SET reason_kv=jsonb_set(COALESCE(reason_kv,'{}'::jsonb),'{close,decision_id}',to_jsonb($3::bigint))
			WHERE (id=$1 OR execution_id=$2)`, p.id, closeExecID, decID); err != nil {
			w.rej.Inc("write_err")
			log.Printf("WARN [guard] 仓 %d 归因拍id回补败（decision#%d）: %v", p.id, decID, err)
		}
	}
}
