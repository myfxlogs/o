// retire.go —— 提案队列+armed_ttl 策略面卫生闸（T-0161 自 run.go 拆立：
// eval 联动退位+陈旧回收面；T-0258 tag3 策略退役归位本件）。
// 溯源面=fin_proposal.retire_reason/retired_at（0065）+策略面
// fin_strategy_transition——每条退役径必落因。
package lifecycle

import (
	"context"
	"log"
	"strings"

	"o/internal/platform/execfam"
)

// retireEvalRejected eval 翻拒联动退位（T-0161 施工项①）：eval verdict=
// rejected 后，同 eval_id 的 fin_proposed/fin_armed 提案即失据（判定翻案
// =提案空气化），当日退位零滞留。幂等=state 谓词只命中未退行；触发径=
// ev_eval（0064 实质变触发器——verdict 翻面即醒 lifecycle，本拍即扫）。
// live/probe 策略行与持仓零触（提案只是派生凭据，仓位治理归 guard/lifecycle）。
func (r *Runner) retireEvalRejected(ctx context.Context) error {
	tag, err := r.pool.Exec(ctx, `UPDATE fin_proposal p
		SET state='fin_retired', retire_reason='eval_rejected', retired_at=now()
		WHERE p.state IN ('fin_proposed','fin_armed')
		AND EXISTS (SELECT 1 FROM fin_opp_eval e WHERE e.id=p.eval_id AND e.verdict='rejected')`)
	if err != nil {
		r.rej.Inc("write_err")
		return err
	}
	if tag.RowsAffected() > 0 {
		log.Printf("[lifecycle] eval 翻拒联动退役 %d 提案（eval_rejected——判定翻案提案失据，当日退位零滞留）", tag.RowsAffected())
	}
	return nil
}

// retireStaleProposed 陈旧提案回收（T-0161 施工项②）：fin_proposed 超阈未
// 被吸收（executor 缺席/关联对象过期）→fin_retired——提案不再无限堆积占位。
// TTL=config lifecycle.proposal_stale_ttl_h，键缺/非正=默认 24h（不配键不瘫，
// armed_ttl_h 同例）。幂等=state+created_at 谓词；退后 eval 仍在——verdict
// 仍 proposed 的合法机会由评估写方下拍重新起草（open 闸只数未退行）。
func (r *Runner) retireStaleProposed(ctx context.Context) error {
	ttl := 24.0
	if v, err := r.cfg.GetFloat("lifecycle.proposal_stale_ttl_h"); err == nil && v > 0 {
		ttl = v
	}
	tag, err := r.pool.Exec(ctx, `UPDATE fin_proposal
		SET state='fin_retired', retire_reason='stale_expired', retired_at=now()
		WHERE state='fin_proposed' AND created_at<now()-make_interval(hours=>$1)`, ttl)
	if err != nil {
		r.rej.Inc("write_err")
		return err
	}
	if tag.RowsAffected() > 0 {
		log.Printf("[lifecycle] fin_proposed 超 %.0fh 陈旧回收 %d 行（stale_expired——提案队列止胀）", ttl, tag.RowsAffected())
	}
	return nil
}

// retireStaleArmedStrategies armed_ttl tag3 策略面退役（T-0258 根修）。
// 判据①活动锚=执行侧证据最新戳：GREATEST(entered_at, fin_position 末次
// 开仓, fin_execution 末次尝试, fin_eval_reject 末次闸拒, fin_exec_drill
// 末次毕业凭据) 超 ttl 才退——被开仓闸持续拒的活策略（拦在开仓前、零
// position/execution）拒留痕即活动证据，全拒≠不活（7 条 live
// funding-hedge 误杀根修）；真 dormant 照退语义不丢。fin_exec_drill
// 锚（升件#10280）：probe→live 钦定毕业凭据产能证据——非 funding 族
// probe 拿不到 eval_reject 锚（闸域集限定）、live 前又无 position/
// execution，凭据行是 probe 唯一可产活动证；漏锚=probe 恒死
// entered_at+ttl 4h 黑洞。fin_eval_reject 无 strategy_ref/venue 列——按
// inst_id+direction 配且限 funding 闸域模板（rejectEvalReason 唯一写方、
// 落件模板值硬记 'funding-hedge'：xvenue-carry 拒行同归此值，故以闸域集
// 配非 s.template_ref 等值）。
// 留痕②：退役逐行走 Transition（degraded 超龄径同例——原裸 UPDATE 零
// transition 行=T-0255 取证断点根修），reason=armed_ttl_expired 同因续用。
func (r *Runner) retireStaleArmedStrategies(ctx context.Context, ttl float64) error {
	fam := execfam.FundingHedgeList() // T-0392：闸域族集=execfam 册同源（原 fundingHedgeFamily 本地册归并）
	rows, err := r.pool.Query(ctx, `SELECT s.id, s.inst_id, s.template_ref, s.direction,
		COALESCE((SELECT p.net_apr FROM fin_proposal p WHERE p.id=s.proposal_ref),0)
		FROM fin_strategy s
		WHERE s.state IN ('live','probe') AND NOT EXISTS(
			SELECT 1 FROM fin_position p WHERE p.strategy_ref=s.id AND p.state<>'closed')
		AND GREATEST(s.entered_at,
			(SELECT max(p2.opened_at) FROM fin_position p2 WHERE p2.strategy_ref=s.id),
			(SELECT max(e.created_at) FROM fin_execution e WHERE e.strategy_ref=s.id),
			(SELECT max(ej.ts) FROM fin_eval_reject ej
				WHERE ej.inst_id=s.inst_id AND ej.direction=s.direction
				AND s.template_ref=ANY($2)),
			(SELECT max(d.ts) FROM fin_exec_drill d WHERE d.strategy_ref=s.id)
		)<now()-make_interval(hours=>$1)`, ttl, fam)
	if err != nil {
		r.rej.Inc("write_err")
		return err
	}
	type cand struct {
		id         int64
		inst, tmpl string
		dir        string
		refAPR     float64
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.inst, &c.tmpl, &c.dir, &c.refAPR); err != nil {
			rows.Close()
			return err
		}
		cands = append(cands, c)
	}
	rows.Close()
	var ids []int64
	alive := 0
	for _, c := range cands {
		// O-39955 径B 信号存续锚：「等信号」算活动不算休眠——休眠候选
		// 先过信号死判（复用 entryGate 族判词同函数，判据一源律）：
		// 信号活着（eval 仍 proposed/率同号/报价守基准）=豁免本轮退役，
		// 信号死=照退 armed_ttl_expired。读败=fail-closed 不豁免（判据
		// 缺席视同信号死——与 entryGate 延评语义同向：不虚构存续）。
		if r.signalAlive(ctx, c.inst, c.tmpl, c.dir, c.refAPR) {
			alive++
			continue
		}
		ids = append(ids, c.id)
	}
	if alive > 0 {
		log.Printf("[lifecycle] armed_ttl 候选 %d 行中 %d 行信号存续豁免（等信号=活动非休眠——O-39955）", len(cands), alive)
	}
	for _, id := range ids {
		if err := Transition(ctx, r.pool, id, "retired", "armed_ttl_expired", false); err != nil {
			r.rej.Inc("write_err")
			return err
		}
		log.Printf("[lifecycle] 策略 #%d armed_ttl 超 %.0fh 退役（armed_ttl_expired——窗内零执行侧活动且入场信号已死）", id, ttl)
	}
	return nil
}

// signalAlive 入场信号存续判据（O-39955 径B——entryCondition 族分流
// 同判词减宏观爆点日历闸：宏观延开是暂时市况非信号死，不入存续判）。
// 族判词函数直调（dirEntryGate/fundingEntryGate/volEntryGate 同源——
// 判据一源律，锚径禁第二套信号数学）；读败/行缺=各 gate 自身 fail-
// closed 语义延评=视同信号死不豁免（与毕业闸同向：不虚构存续证）。
// O-41370 泛化存续判：default 臂不再手工族谱——funding 族册
// （execfam.FundingHedge 唯一真源）∧perp 前缀向仍走 fundingEntryGate
// （费率同号更严判词钉死——判词本体零改），余向=dirEntryGate 同款
// eval 行存续判直调（最新 fin_opp_eval proposed∧72h 内=活；行缺/陈/
// rejected/读败=死 fail-closed 一字不动）。族谱漏收编类病绝根——
// eval 臂新族注册即自动免疫（migrate_table 派生哲学同判：判据从通用
// 产物推导非手工登记）。族属前置的实证必要：mt5_dir_mom direction
// 词复用 long_perp/short_perp 族位约定（腿原语=cfd_* 才是真相面）——
// 纯 direction 前缀路由会把 CFD 动量误送 funding 判词（md_funding 无
// CFD 源=恒死=78 尸病灶本体）；模板族判据才把「词复用」与「语义同族」
// 分开。funding 族非 perp 向（xvenue cfd 副腿）落泛化 eval 判——
// 行缺=死不虚构豁免。
func (r *Runner) signalAlive(ctx context.Context, inst, tmpl, dir string, refAPR float64) bool {
	switch {
	case tmpl == "dcd_call" || tmpl == "dcd_put" ||
		tmpl == "vol_sell_single_call" || tmpl == "vol_sell_strangle":
		ok, _ := r.volEntryGate(ctx, inst, refAPR)
		return ok
	case dirSignalEntryTmpl[tmpl]:
		// O-52666：与 entryCondition 同册消费——mt5_dir_mom 旧靠 default
		// 泛化径恰落 dirEntryGate（语义碰巧对），显式收编防下一族再漂。
		ok, _ := r.dirEntryGate(ctx, inst, tmpl, dir)
		return ok
	default:
		if execfam.FundingHedge(tmpl) &&
			(strings.HasPrefix(dir, "short_perp") || strings.HasPrefix(dir, "long_perp")) {
			ok, _ := r.fundingEntryGate(ctx, inst, dir)
			return ok
		}
		ok, _ := r.dirEntryGate(ctx, inst, tmpl, dir)
		return ok
	}
}

// retireStalePaper paper 沙箱超龄退役（T-0286）：paper 行原无任何退役径
// ——滞留 paper 永占同键唯一槽（venue,inst_id,direction,template_ref），
// 上游起草闸「同键无非 retired 策略不起草」+领取端同键吸收径合围=墓碑锁
// （BTC-USD 季度对儿 3 天 24 提案连环吸收实证；degraded 同病 T-0098 先例
// 修）。TTL=config lifecycle.paper_ttl_h，键缺/非正=默认 168h（7d——
// 观测最大毕业龄锚定：286157 paper 滞 139h 后于 11-01 毕业、286894 滞
// 90.7h 同日毕业，72h 缺省会误杀慢毕业行；7d=21 个 funding 结算窗，
// 超窗未毕业=经济性证据已足，留行只锁键不产值；不配键不瘫）。纯龄锚
// 无活动豁免——活动豁免（T-0258 live/probe 径语义）会让「每 8h 一 fill
// 恒负 carry」行永生，锁键病灶复现。退役走 Transition 留痕
// （reason=paper_ttl_expired）；
// paper=沙箱虚拟面，fin_paper_fill 事实行零触、零钱径。
func (r *Runner) retireStalePaper(ctx context.Context) error {
	ttl := 168.0
	if v, err := r.cfg.GetFloat("lifecycle.paper_ttl_h"); err == nil && v > 0 {
		ttl = v
	}
	rows, err := r.pool.Query(ctx, `SELECT id FROM fin_strategy
		WHERE state='paper' AND entered_at < now() - make_interval(hours => $1)`, ttl)
	if err != nil {
		r.rej.Inc("write_err")
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := Transition(ctx, r.pool, id, "retired", "paper_ttl_expired", false); err != nil {
			r.rej.Inc("write_err")
			return err
		}
		log.Printf("[lifecycle] #%d paper 超 %.0fh 退役（paper_ttl_expired——沙箱超龄同键槽释放）", id, ttl)
	}
	return nil
}

// retireStaleDegraded degraded 超龄退役（T-0098 方案 A：degraded=暂停待复盘——
// 有界暂停合莫环自净，无限期暂停=墓碑锁同键去重，BTC #1 实证 860 提案被吸）。
// TTL=config strategy.degraded_ttl_hours，键缺/非正=默认 24h（自疗径不配键不瘫）。
// （fin_0175 件②随搬：run.go 棘轮满线——退役面归位本件）。
func (r *Runner) retireStaleDegraded(ctx context.Context) error {
	ttl := 24.0
	if v, err := r.cfg.GetFloat("strategy.degraded_ttl_hours"); err == nil && v > 0 {
		ttl = v
	}
	rows, err := r.pool.Query(ctx, `SELECT id FROM fin_strategy
		WHERE state='degraded' AND entered_at < now() - make_interval(hours => $1)`, ttl)
	if err != nil {
		r.rej.Inc("write_err")
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := Transition(ctx, r.pool, id, "retired",
			"degraded 超龄自动退役——莫环重生窗", false); err != nil {
			r.rej.Inc("write_err")
			return err
		}
		log.Printf("[lifecycle] #%d degraded 超 %.0fh 自动退役（莫环重生窗——同键解锁复评）", id, ttl)
	}
	return nil
}

// retireStaleArmed armed 提案卫生闸（T-0069：同键只留最新一行 armed——
// 被吸收/被取代的旧武装退役，表不再随周期线性胀；paper/probe/live 语义零触）。
func (r *Runner) retireStaleArmed(ctx context.Context) error {
	tag, err := r.pool.Exec(ctx, `UPDATE fin_proposal SET state='fin_retired',retire_reason='superseded_armed',retired_at=now()
		WHERE state='fin_armed' AND id NOT IN (
			SELECT max(id) FROM fin_proposal WHERE state='fin_armed'
			GROUP BY inst_id,direction)`)
	if err == nil && tag.RowsAffected() > 0 {
		log.Printf("[lifecycle] armed 退役 %d 行（同键只留最新——淤积卫生闸）", tag.RowsAffected())
	}
	// T-0136 ②armed 超龄退役：提案/策略 armed 超 lifecycle.armed_ttl_h
	//（缺省 24h）未开火→自动退役+留痕（释放额度预算+T-0069 淤积同族治）。
	// T-0161 补溯源列（armed_ttl_expired）——每条退役径必落因。
	ttl := 24.0
	if v, err := r.cfg.GetFloat("lifecycle.armed_ttl_h"); err == nil && v > 0 {
		ttl = v
	}
	tag2, err2 := r.pool.Exec(ctx, `UPDATE fin_proposal SET state='fin_retired',
		retire_reason='armed_ttl_expired', retired_at=now()
		WHERE state='fin_armed' AND created_at<now()-make_interval(hours=>$1)`, ttl)
	if err2 == nil && tag2.RowsAffected() > 0 {
		log.Printf("[lifecycle] armed 提案超 %.0fh 退役 %d 行（未开火额度释放）", ttl, tag2.RowsAffected())
	}
	// T-0258：tag3 策略面拆 retire.go——活动锚改执行侧证据+退役走
	// Transition 留痕（裸 UPDATE 零 transition 行=T-0255 取证断点根修）。
	err3 := r.retireStaleArmedStrategies(ctx, ttl)
	if err != nil {
		return err
	}
	if err2 != nil {
		return err2
	}
	return err3
}
