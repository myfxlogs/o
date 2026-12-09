// dirline.go —— 方向族亏损预算熔断（工单#10413——业主令⑧ 2026-11-11：
// 族级累计亏损=实现+浮亏合并 ≥本金总额×预算比 → 族级熔断：模板禁（冻结新开）
// +族策略降级（停 reopen）+族仓全平+升件待业主复审；界内收益不封顶）。
// 族判别=机械可证不凭名册：在仓行腿集全同边（净裸 delta）即方向位——hedged
// 结构腿集双边对称自然排除；DCD 类无腿产品不在测域（其险由 dd_30d 账本线
// 与族级退役闸分守）。方向族=template_ref 粒度（fin_opp_template↔grammar 1:1）。
// 亏损口径（ticket 钦定先行件）：实现=fin_cashflow 六损益 kind（venue<>'sim'，
// position_ref→strategy→template_ref 全史累计）；浮亏=族在仓方向位逐 inst 现读
// mark 盯市（net_qty×last−net_cost，取 filled 腿 qty_base×px——mark 缺=该 inst
// 让位+dir_mark_missing 计数,实现口径照判不虚构）。本金=md_equity_curve
// ledger|report_daily 稳定币种和（O-70660 币量本位分母——<48h 鲜,同
// idle_capital 判据;缺/陈=fail-closed 本拍不判）。
// 触线动作序：latch 键 guard.dir_broken.<T>=true 先落（防重复熔断+重启后续平
// 定向）→模板 enabled=false→族策略（live/probe/paper 合法迁移集）降级→升件
// →逐仓 dir_loss_breaker 强制平（复用 tend 径:过闸/反向原子平/节拍重试）。
// 复位语义：latch 永不自清——解封=显式热改 guard.dir_broken.<T>=false+模板
// enabled 回填+策略回迁（业主复审件,机面不复位,dd_30d 同律）。
package guard

import (
	"context"
	"fmt"
	"log"

	"o/internal/platform/legset"
)

const dirTrigKind = "dir_loss_breaker" // 熔断触发名（fin_guard_close.trigger 留痕）

const dirPnlKinds = "'fee','funding_settle','trade_pnl','rollback_cost','spot_buy','spot_sell'"

// dirScan 一拍：latch 续平→方向族测量→触线动作链。
func (w *Warden) dirScan(ctx context.Context) {
	pct, err := w.getF("guard.dir_loss_budget_pct")
	if err != nil || pct <= 0 {
		w.rej.Inc("dir_missing_param")
		return
	}
	broken := w.dirBroken(ctx) // latch 集续平——重启失忆不影响,latch 在库定向
	for fam := range broken {
		w.dirFlatten(ctx, fam)
	}
	var nav float64 // 本金基线=稳定币量分母（O-70660 业主裁 Q2：判决分母迁币量——ledger|report_daily 按币簿记行稳定币种和；ccy='NAV' USD 聚合退居展示面）
	if err := w.pool.QueryRow(ctx, `SELECT COALESCE(sum(eq),0) FROM (
		SELECT DISTINCT ON (ccy) equity AS eq FROM md_equity_curve
		WHERE venue='ledger' AND src='report_daily'
		  AND ccy IN ('USDT','USDC','USD')
		  AND ts>now()-interval '48 hours'
		ORDER BY ccy, ts DESC) t`).Scan(&nav); err != nil || nav <= 0 {
		w.rej.Inc("dir_nav_missing")
		return
	}
	budget := pct * nav
	for _, fam := range w.dirWatch(ctx, broken) { // 方向族现值集（latch 已断族不重测）
		realized, err := w.dirRealized(ctx, fam)
		if err != nil {
			w.rej.Inc("dir_measure_err")
			continue
		}
		floating, err := w.dirFloating(ctx, fam)
		if err != nil {
			w.rej.Inc("dir_measure_err")
			continue
		}
		loss := realized + floating
		if loss >= 0 {
			continue // 未亏零动作（收益界内不封顶——本件只管亏损侧）
		}
		if -loss < budget {
			continue // 阈下不误触（测试锚）
		}
		w.dirTrip(ctx, fam, -loss, realized, floating, budget, nav)
	}
}

// dirBroken latch 集读（app_config guard.dir_broken.<T>=true——熔断态唯一真源；
// 读败=空集让位不虚构断态）。
func (w *Warden) dirBroken(ctx context.Context) map[string]bool {
	rows, err := w.pool.Query(ctx,
		`SELECT substring(key from 'guard\.dir_broken\.(.+)$') FROM app_config
		WHERE key LIKE 'guard.dir_broken.%' AND value='true'::jsonb`)
	if err != nil {
		w.rej.Inc("write_err")
		return nil
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil && k != "" {
			out[k] = true
		}
	}
	return out
}

// dirWatch 方向族现值集：在仓行腿集全同边（HAVING count(DISTINCT side)=1
// 有腿且单边）的 template_ref——latch 族除外。simdrill% 演习族不入闸域。
func (w *Warden) dirWatch(ctx context.Context, broken map[string]bool) []string {
	rows, err := w.pool.Query(ctx, `SELECT DISTINCT s.template_ref
		FROM fin_position p
		JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.state<>'closed' AND s.template_ref NOT LIKE 'simdrill%'
		AND EXISTS (
			SELECT 1 FROM fin_order_leg l WHERE l.execution_id=p.execution_id
			  AND l.state='filled'
			GROUP BY l.execution_id HAVING count(DISTINCT l.side)=1)`)
	if err != nil {
		w.rej.Inc("write_err")
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil && !broken[t] {
			out = append(out, t)
		}
	}
	return out
}

// dirRealized 族实现盈亏：六损益 kind 族全史累计（venue<>'sim'——同盈利报告口径）。
func (w *Warden) dirRealized(ctx context.Context, fam string) (float64, error) {
	var v float64
	err := w.pool.QueryRow(ctx, `SELECT COALESCE(sum(cf.amount),0) FROM fin_cashflow cf
		JOIN fin_position p ON p.id=cf.position_ref
		JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE s.template_ref=$1 AND cf.venue<>'sim'
		AND cf.kind IN (`+dirPnlKinds+`)`, fam).Scan(&v)
	return v, err
}

// dirFloating 族浮亏：在仓方向位逐 inst mark 盯市（net_qty×last−net_cost；
// 腿基量=legBaseQty 单源——O-70980：sz_unit=contract 腿 qty_base 缺时按
// sz×ctVal 折 base 盯市，产线合约腿 qty_base NULL 不再结构性失明；腿量纲
// 未消歧/px 缺=该 inst 整体让位+dir_leg_px_missing 计数——缺据不虚零也不
// 放大；mark 缺同律让位 dir_mark_missing）。
func (w *Warden) dirFloating(ctx context.Context, fam string) (float64, error) {
	rows, err := w.pool.Query(ctx, `SELECT l.inst_id, l.venue, l.side, l.sz, l.sz_unit, l.qty_base, l.px
		FROM fin_order_leg l
		JOIN fin_position p ON p.execution_id=l.execution_id
		JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE s.template_ref=$1 AND p.state<>'closed' AND l.state='filled'
		AND p.execution_id IN (
			SELECT execution_id FROM fin_order_leg WHERE state='filled'
			GROUP BY execution_id HAVING count(DISTINCT side)=1)`, fam)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type instAgg struct {
		qty, cost float64
		bad       bool
	}
	aggs := map[[2]string]*instAgg{}
	for rows.Next() {
		var inst, ven, side string
		var sz float64
		var su *string
		var qtyBase, px *float64
		if err := rows.Scan(&inst, &ven, &side, &sz, &su, &qtyBase, &px); err != nil {
			return 0, err
		}
		key := [2]string{ven, inst}
		a := aggs[key]
		if a == nil {
			a = &instAgg{}
			aggs[key] = a
		}
		l := leg{inst: inst, venue: ven, side: side, sz: sz}
		if su != nil {
			l.szUnit = *su
		}
		if qtyBase != nil {
			l.qtyBase = *qtyBase
		}
		s, sok := legSign(side)
		q, qok := w.legBaseQty(ctx, l)
		if px == nil || !sok || !qok {
			a.bad = true
			w.rej.Inc("dir_leg_px_missing")
			continue // 量纲未消歧/px 缺=该腿不可测——inst 整体让位不虚构
		}
		sq := s * q
		a.qty += sq
		a.cost += sq * *px
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var sum float64
	for key, a := range aggs {
		if a.bad {
			continue // 腿不可测→该 inst 浮亏让位（实现口径照判）
		}
		// O-41384：mark 双源——ticks 降级订阅面会死（非活跃 inst 陈帧），
		// mark_index 独木续供；单读 ticks=尸价喂族熔断（CRML 14h 陈帧
		// 实案 4.5% 误差）。mark<=0=缺让位——零价按全损判=放大虚构。
		// O-41385：价源=legset.MarkPx 单源（venue+inst 匹配形——原平行件收编）。
		mark, _, _, mok := legset.MarkPx(ctx, w.pool, key[0], key[1])
		if !mok || mark <= 0 {
			w.rej.Inc("dir_mark_missing")
			continue // mark 缺=该 inst 浮亏让位（实现口径照判）
		}
		sum += a.qty*mark - a.cost
	}
	return sum, nil
}

// dirTrip 触线动作链（顺序=latch→模板禁→族策略降级→升件→全平——latch 先落
// 保败序下轮仍定向，升件在动作前=复审件先见后动同拍）。
func (w *Warden) dirTrip(ctx context.Context, fam string, loss, realized, floating, budget, nav float64) {
	key := dirLatchKey(fam)
	if _, err := w.pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES($1,'true'::jsonb) ON CONFLICT (key) DO UPDATE SET value='true'`, key); err != nil {
		w.rej.Inc("write_err")
		log.Printf("ALERT [guard] ERROR 方向熔断 latch 落败（%v）——本拍不动作防半熔断", err)
		return
	}
	tx, err := w.pool.Begin(ctx) // 模板禁+族策略降级同事务（冻新提案+停 reopen 双翼）
	if err != nil {
		w.rej.Inc("write_err")
		return
	}
	// O-33393 禁因机读化：熔断禁用落禁因三件套（state='disabled' 钦定禁
	// 态+disabled_reason 人读因+ban_premise_kind='none'——亏损熔断=机器
	// 触发非 venue 前提，复核拍不重核归业主复审径）。
	if _, err := tx.Exec(ctx, `UPDATE fin_opp_template SET enabled=false,state='disabled',
		disabled_reason=$2,banned_at=now(),ban_premise=NULL,ban_premise_kind='none' WHERE template=$1`,
		fam, "方向族亏损熔断——dirTrip latch（"+dirTrigKind+"，族级降级待业主复审）"); err != nil {
		w.rej.Inc("dir_freeze_err") // 模板行缺/面异=计数续行（停仓不阻）
	}
	// 合法迁移集=live/probe/paper→degraded（proposed 无仓不入——
	// 模板禁已冻其新提案径；lifecycle.legal 闭集同律）。
	if _, err := tx.Exec(ctx, `INSERT INTO fin_strategy_transition(strategy_id,from_state,to_state,reason)
		SELECT id,state,'degraded',$2 FROM fin_strategy
		WHERE template_ref=$1 AND state IN ('live','probe','paper')`,
		fam, "方向族亏损熔断——族级降级待业主复审（"+dirTrigKind+"）"); err != nil {
		tx.Rollback(ctx)
		w.rej.Inc("write_err")
		return
	}
	res, err := tx.Exec(ctx, `UPDATE fin_strategy SET state='degraded',entered_at=now()
		WHERE template_ref=$1 AND state IN ('live','probe','paper')`, fam)
	if err != nil {
		tx.Rollback(ctx)
		w.rej.Inc("write_err")
		return
	}
	degraded := res.RowsAffected()
	if err := tx.Commit(ctx); err != nil {
		w.rej.Inc("write_err")
		return
	}
	anomaly := w.dirAnomaly(ctx, fam)
	anomalyNote := ""
	if len(anomaly) > 0 {
		anomalyNote = fmt.Sprintf(";畸形仓 %d 件待人平(ids=%v——自动平仓径接 1/2 腿契约)", len(anomaly), anomaly)
	}
	note := fmt.Sprintf("方向族亏损熔断:族=%s 累计亏损 %.2f ≥预算 %.2f（=本金NAV %.2f×预算比;实现 %.2f+浮亏 %.2f）——模板禁+%d 策略降级+族仓全平,待业主复审%s(解封=显式 guard.dir_broken.%s=false+模板enabled+策略回迁)",
		fam, loss, budget, nav, realized, floating, degraded, anomalyNote, fam)
	if _, err := w.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('仓巡','升件','',$1,'守卫环','dir_loss_breaker')`, note); err != nil {
		w.rej.Inc("write_err")
	}
	w.al.Alert(ctx, dirTrigKind, note)
	w.rej.Inc("dir_loss_breaker_tripped")
	log.Printf("ALERT [guard] ERROR %s", note)
	w.dirFlatten(ctx, fam)
}

// dirLatchKey latch 键拼（trip/测试同径——键形单源防漂）。
func dirLatchKey(fam string) string { return "guard.dir_broken." + fam }
