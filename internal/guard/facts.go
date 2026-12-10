package guard

// 事实读面与状态写面（guard 拆件：核心循环见 guard.go）。

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"

	"o/internal/platform/posreason"
)

// fundingRate funding 行读件（latest=已结算/next=预测分口径；无行/空值=false）。
// T-0128 同病灶过闸：funding 行亦断言新鲜度——结算窗 8h 故阈=9h
// （guard.funding_max_age_min 缺省 540min；陈行=缺 fail-closed）。
func (w *Warden) fundingRate(ctx context.Context, inst, col string) (float64, bool) {
	var rate *float64
	var ts time.Time
	err := w.pool.QueryRow(ctx, fmt.Sprintf(
		"SELECT %s,ts FROM md_funding WHERE inst_id=$1 AND %s IS NOT NULL ORDER BY ts DESC LIMIT 1",
		col, col), inst).Scan(&rate, &ts)
	if err != nil || rate == nil {
		return 0, false
	}
	maxMin := 540.0
	if v, err := w.getF("guard.funding_max_age_min"); err == nil && v > 0 {
		maxMin = v
	}
	if time.Since(ts) > time.Duration(maxMin*float64(time.Minute)) {
		return 0, false
	}
	return *rate, true
}
func (w *Warden) latestFunding(ctx context.Context, inst string) (float64, bool) {
	return w.fundingRate(ctx, inst, "funding_rate")
}
func (w *Warden) nextFunding(ctx context.Context, inst string) (float64, bool) {
	return w.fundingRate(ctx, inst, "next_funding_rate")
}

// driftKill 腿量漂移确认链（O-70650 根修——旧 notional 现价口径废）：
// 判据=driftEval 产 diffBps（|relLossA−relLossB| 腿量缺失率差分，价格/
// 基差零入量）。链序：①幼仓宽赦前置——age<guard.drift_min_age_min
//
//	（缺省 30min）整段跳判不播种（开仓瞬时量不对称不入基线）；
//
// ②基线播种——drift_open_bps NULL=宽赦后首拍实算落列零杀（沉降稳态
//
//	残差入基线，粒度/部分成交持续残差先入列次拍起 band_eff 接管）；
//
// ③band_eff=max(exec.hedge_band_bps, guard.drift_band_mult×|drift_open|)
//
//	——band 须>双腿持续量残差实测（mult 缺省 2.0）；
//
// ④diff≤band_eff=清 breach 位不杀；
// ⑤滞回确认——diff>band_eff 须持续 guard.drift_confirm_s（缺省 300s）
//
//	跨拍=不可逆证据（单拍毛刺/venue 读抖/外部瞬时态不杀——79253 误杀
//	止血同哲学：guard杀仓须 irreversible证据）。重启 breach 图清零
//	重计=保守向（证据链断即重新取证）。
//
// O-82061 灾难绝对闸（复审#82804 驳回根修）：②与③之间插入播种前
// 绝对闸——diffBps≥guard.drift_catastrophic_bps（缺省 9000=单腿
// relLoss 差分 90%，「venue 实读量接近零/缺失且另一腿仍在」的等效
// diffBps 判据）直通滞回确认链杀。闸位在播种/band_eff 之前：
// 灾难值永不入 drift_open_bps、band_eff/噪声自适应/任何播种值一律
// 不覆盖（spec 钦定——宽赦期腿全损跨期后首拍 diff=10000 被无上限
// 播种→band_eff=20000 永不触发=腿损盲实证案）。配套基线上限
// guard.drift_seed_max_bps（缺省 1000bps=生理基差噪声上界）：
// 播种写 min(diff,seed_max)；band_eff 再钳 mult×seed_max——存量
// 污染基线（部署窗已落大值）同被上限归一，持续超带宽照杀。
// 取舍=「播种前绝对闸」主径+基线/带宽上限兜底（spec 二选一取前者，
// 上限件为 spec②「基线播种必须有上限」独立要求的同链兑现）。
func (w *Warden) driftKill(ctx context.Context, posID int64, opened time.Time, diffBps, bandBps float64) bool {
	// 幼仓宽赦前置（O-70650）：age<drift_min_age_min（缺省 30min——腿
	// venue 到账/结算沉降窗）整段跳判——基线也不播：开仓瞬时量不对称
	// （部分成交/腿结算在途）不入基线，宽赦期满首拍=沉降后稳态基线，
	// band_eff=max(hedge_band,mult×|基线|) 只罩**持续性**粒度残差——
	// 基线越紧漂移检出越灵（开仓摩擦在量口径下本就不入指标，残差基线
	// 取稳态值=spec「band>摩擦实测」的量纲对应件）。
	minAge := 30.0
	if v, err := w.getF("guard.drift_min_age_min"); err == nil && v > 0 {
		minAge = v
	}
	if w.clock().Sub(opened) < time.Duration(minAge*float64(time.Minute)) {
		return false
	}
	catBps := 9000.0
	if v, err := w.getF("guard.drift_catastrophic_bps"); err == nil && v > 0 {
		catBps = v
	}
	seedMax := 1000.0
	if v, err := w.getF("guard.drift_seed_max_bps"); err == nil && v > 0 {
		seedMax = v
	}
	// ②灾难绝对闸（O-82061）：diff≥cat=单腿近全损实锤域——播种前判，
	// 灾难值永不入基线；滞回确认同链（不可逆腿量证据哲学不变——
	// ge=true 等值亦越界，spec「达到/高于灾难阈杀」）。
	if diffBps >= catBps {
		return w.driftSustain(posID, diffBps, catBps, true)
	}
	var open *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT drift_open_bps FROM fin_position WHERE id=$1", posID).Scan(&open); err != nil || open == nil {
		seed := diffBps
		if seed > seedMax {
			seed = seedMax // 基线上限：只承认生理噪声上界内值——超界残差
			// 由 band_eff=mult×seed_max 兜住走正常判死链，不入基线。
		}
		if _, err := w.pool.Exec(ctx,
			"UPDATE fin_position SET drift_open_bps=$2 WHERE id=$1 AND drift_open_bps IS NULL", posID, seed); err != nil {
			w.rej.Inc("write_err")
		}
		return false // 基线播种拍零杀
	}
	bandEff := bandBps
	mult := 2.0
	if v, err := w.getF("guard.drift_band_mult"); err == nil && v > 0 {
		mult = v
	}
	if m := mult * math.Abs(*open); m > bandEff {
		bandEff = m
	}
	if ceil := mult * seedMax; bandEff > ceil {
		bandEff = ceil // 绝对兜底：band_eff 永不超「最大合法基线×mult」——
		// 存量污染基线/未来配置漂移均被归一，持续超带宽照走判死链。
	}
	return w.driftSustain(posID, diffBps, bandEff, false)
}

// driftSustain 滞回确认公共尾（O-82061 自 driftKill 拆出——灾难闸与
// band_eff 两判据共用同一 breach 计时面）：diff 越界首见记时，
// 须持续 guard.drift_confirm_s（缺省 300s）跨拍=不可逆证据→杀；
// 回落清位=证据链断重新取证。ge=true 灾难闸口径（diff≥limit 越界
// 等值亦杀）；ge=false band 口径（diff>limit 越界，等值=带内）。
func (w *Warden) driftSustain(posID int64, diffBps, limit float64, ge bool) bool {
	now := w.clock()
	over := diffBps > limit
	if ge {
		over = diffBps >= limit
	}
	if !over {
		delete(w.drift.breach, posID) // 回带内=证据链断——确认计时清零
		return false
	}
	start, seen := w.drift.breach[posID]
	if !seen {
		w.drift.breach[posID] = now
		start = now
	}
	confirm := 300.0
	if v, err := w.getF("guard.drift_confirm_s"); err == nil && v > 0 {
		confirm = v
	}
	if now.Sub(start) < time.Duration(confirm*float64(time.Second)) {
		return false // 滞回确认窗内——等持续实证
	}
	delete(w.drift.breach, posID)
	return true
}

func (w *Warden) getF(k string) (float64, error) {
	// T-0046 ④根修：单型 string 解读废裸数字键（canon config-json-type-fragility） ——改走平台双型读器（number|string 两形皆收）。
	return w.cfg.GetFloat(k)
}

// note skip 态限频结构化日志（T-0046 ④c——无触发也是决策必须可观测； 计数器有可见出口，10min 键级节流防噪音——alert 级噪音禁线）。
func (w *Warden) note(key, msg string) {
	if w.notes == nil {
		w.notes = map[string]time.Time{}
	}
	if t, ok := w.notes[key]; ok && time.Since(t) < 10*time.Minute {
		return
	}
	w.notes[key] = time.Now()
	log.Printf("[guard] skip 态可见化: %s", msg)
}

// retryKeys 重试节拍键（缺任一=整轮 fail-closed 跳过）。
func (w *Warden) retryKeys() (backoff, maxAtt int64, err error) {
	bf, err1 := w.getF("guard.retry_backoff_seconds")
	ma, err2 := w.getF("guard.retry_max_attempts")
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("guard.retry_* 键缺件 fail-closed: %v/%v", err1, err2)
	}
	return int64(bf), int64(ma), nil
}

func (w *Warden) markClosing(ctx context.Context, posID int64, trig string) error {
	w.markPosClosing(ctx, posID) // FSM open→closing 尽力写（#25806——漂移由 reconcile 兜）
	_, err := w.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,attempts,last_try_at,last_attempt_at,updated_at)
		VALUES($1,'closing',$2,1,now(),now(),now())
		ON CONFLICT(position_id) DO UPDATE SET state='closing',trigger_kind=$2,
		  attempts=fin_guard_close.attempts+1,last_try_at=now(),last_attempt_at=now(),updated_at=now()`, posID, trig)
	if err != nil {
		w.rej.Inc("write_err")
	}
	return err
}

func (w *Warden) markFailed(ctx context.Context, posID int64, reason string) {
	if _, err := w.pool.Exec(ctx,
		`UPDATE fin_guard_close SET state='close_failed',last_error=$2,updated_at=now() WHERE position_id=$1`, posID, reason); err != nil {
		w.rej.Inc("write_err")
	}
}

// noteAttemptFail 平仓尝试败因落表（T-0428）——state 不迁（sizer 败径按节拍
// 原样重试，状态机语义不动）；last_error 逐次覆盖为最新败因，平成不清（
// attempts>1 的仓靠它记「为什么重试过」——清了记忆即断）。
func (w *Warden) noteAttemptFail(ctx context.Context, posID int64, reason string) {
	if _, err := w.pool.Exec(ctx,
		`UPDATE fin_guard_close SET last_error=$2,updated_at=now() WHERE position_id=$1`, posID, reason); err != nil {
		w.rej.Inc("write_err")
	}
}

// markClosed 平仓成交态迁移（同 tx：原仓+反向腿衍生仓行一并 closed——衍生行不关 =哨戒自触发循环；guard 子面记录收官）。
// T-0415 红桩①：态迁提交后续写 ops_decision close 行——触发判据+实况（reason）
// +实现的vs期望的（payload expected_net_apr/realized_usd/expected_carry_usd），
// 「为什么平」从此可问；记忆写不阻钱径（写败升件自报非回滚已平事实）。
func (w *Warden) markClosed(ctx context.Context, p posRow, closeExecID int64, trig closeTrig) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		w.rej.Inc("write_err")
		return err
	}
	defer tx.Rollback(ctx)
	// O-99830 追加验收（CTO 02:20 平仓归因缺口）：退役原因透传+
	// 价格基准——enrichCloseFacts 单点装配（全平仓径汇于此）。
	w.enrichCloseFacts(ctx, p, closeExecID, &trig)
	// O-70530 订单归因落账：reason_code=判据码（trigger_kind 规范化——
	// posreason 单源词表）+reason_kv={"close":{判据+facts+exec锚}}；
	// decision_id=ops_decision.id 记忆行提交后回补（writeCloseDecision
	// 尾段——记忆面不阻钱径律不变，归因行先落码后补拍id）。
	rcode := posreason.CloseCode(trig.kind)
	rkv, _ := json.Marshal(posreason.CloseKV(rcode, trig.kind, trig.reason,
		trig.facts, 0, closeExecID, "guard"))
	if _, err := tx.Exec(ctx,
		`UPDATE fin_position SET closed_at=now(),reason_code=$3,
			reason_kv=COALESCE(reason_kv,'{}'::jsonb)||$4::jsonb
		 WHERE (id=$1 OR execution_id=$2) AND state<>'closed'`,
		p.id, closeExecID, rcode, string(rkv)); err != nil {
		w.rej.Inc("write_err")
		return err
	}
	// upsert 非 UPDATE（工单#22247：受令末路可及无 guard 行仓——closed 终态
	// 行必立，「attempts 耗尽仓未平」无行滞留面归零；trigger_kind 同步真值）。
	if _, err := tx.Exec(ctx,
		`INSERT INTO fin_guard_close(position_id,state,trigger_kind,closed_at,updated_at)
		 VALUES($1,'closed',$2,now(),now())
		 ON CONFLICT(position_id) DO UPDATE SET state='closed',closed_at=now(),
		   trigger_kind=$2,updated_at=now()`, p.id, trig.kind); err != nil {
		w.rej.Inc("write_err")
		return err
	}
	// T-0046 ⑥：exec 态闭环——原仓 exec 行（open 挂账）+平仓 exec 行一并 closed
	//（不关=earn sweepIdle 的 inFlight 闸永堵——首仓事故实证副作用）。
	if _, err := tx.Exec(ctx, `UPDATE fin_execution SET state='closed'
		WHERE state IN ('open','legged')
		  AND (id=$2 OR id IN (SELECT execution_id FROM fin_position WHERE id=$1))`, p.id, closeExecID); err != nil {
		w.rej.Inc("write_err")
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		w.rej.Inc("write_err")
		return err
	}
	w.writeCloseDecision(ctx, p, closeExecID, trig) // T-0415 红桩①平仓决策行
	return nil
}

// trailingIncomePositive 收益失效判实读（T-0111）：fin_cashflow 归仓行
// kind=funding 近 24h 实收合计>0=仓仍在赚——免超龄处决。读败/无行=false
// 保守侧（证据缺不豁免——fail-closed 回年龄判据）。
func (w *Warden) trailingIncomePositive(ctx context.Context, posID int64) bool {
	var sum float64
	if err := w.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0) FROM fin_cashflow
		WHERE position_ref=$1 AND kind='funding_settle' AND occurred_at>now()-interval '24 hours' AND ccy IN ('USDT','USD') `,
		posID).Scan(&sum); err != nil {
		log.Printf("WARN [guard] 仓 %d trailing 实收读败（豁免判据回退年龄闸）: %v", posID, err)
		return false
	}
	return sum > 0
}
