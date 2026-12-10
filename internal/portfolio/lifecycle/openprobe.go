// openprobe.go —— O-41014 fasttrack probe 开仓消费面（自 fasttrack.go
// 拆出——行棘轮根修；语义件零改，O-52777 一仓律挂点在列）。
package lifecycle

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"o/internal/platform/decision"
	"o/internal/platform/excell"
	"o/internal/platform/execfam"
)

// carryOpenTmpls 收租轨 probe 真仓消费面模板集（O-70590）：carry 族∩
// 演习产能在册（Drillable——真单径实证过的族才给真仓；stake-carry/
// xvenue-carry/sprd 等无产能或归并径族不入本面，probe 滞留虚拟记账
// fail-closed 不冒进）。序定排=execfam.All() 序。
var carryOpenTmpls = func() []string {
	var out []string
	for _, t := range execfam.All() {
		if execfam.EvidenceClass(t) == "carry" && excell.Drillable(t) {
			out = append(out, t)
		}
	}
	return out
}()

// openProbe fasttrack/carry probe 开仓消费面（scan 尾槽——openLive 后）：
// state='probe'∧(criteria.fasttrack=true∨模板∈收租轨集)∧无未平仓→逐个过
// 执行侧闸。armed≠open 脊柱：entryCondition 信号续存判词先行（到点才开——
// 39955 等信号=活动语义同源复用 dirEntryGate 族判词）；cellGate/
// shapeGate/振荡保险丝/冷却窗/r.op.Open（闸+腿构+live_switch+双帽）
// 全继承——本件零越任何执行侧闸。
// O-70590：收租族 probe=真仓小仓执行成本实测装置（carryLiveGate 实收
// 证据源——禁线「执行成本实证必须真仓真单」的供给侧）；并发帽
// lifecycle.carry.max_probe_open 同 fasttrack_max_open 先例。
func (r *Runner) openProbe(ctx context.Context) {
	if r.op == nil {
		return
	}
	rows, err := r.pool.Query(ctx, `SELECT s.id, s.inst_id, s.direction, s.notional_usd,
		COALESCE(s.venue,'okx'), s.template_ref,
		COALESCE(s.criteria->>'evidence_class',''),
		COALESCE((SELECT p.net_apr FROM fin_proposal p WHERE p.id=s.proposal_ref),0)
		FROM fin_strategy s
		WHERE s.state='probe' AND NOT EXISTS (
			SELECT 1 FROM fin_position p WHERE p.strategy_ref=s.id AND p.state<>'closed')
		AND (s.criteria->>'fasttrack'='true' OR s.template_ref = ANY($1))`,
		carryOpenTmpls)
	if err != nil {
		r.rej.Inc("write_err")
		return
	}
	type cand struct {
		spec   OpenSpec
		refAPR float64
		cls    string // ""=fasttrack 直通 / "carry"=收租轨（O-70590）
	}
	var cs []cand
	for rows.Next() {
		var c cand
		var stamped string
		if err := rows.Scan(&c.spec.StrategyRef, &c.spec.InstID, &c.spec.Direction,
			&c.spec.NotionalUSD, &c.spec.Venue, &c.spec.Template, &stamped, &c.refAPR); err != nil {
			rows.Close()
			r.rej.Inc("write_err")
			return
		}
		if stamped == "" {
			stamped = execfam.EvidenceClass(c.spec.Template) // 旧行快照缺=模板册回落同 isCarryTrack
		}
		if stamped == "carry" {
			c.cls = "carry"
		}
		cs = append(cs, c)
	}
	rows.Close()
	carry := r.carryParams() // O-70590：收租轨并发帽件包本拍一次装载
	carryOpen := -1          // 懒计数——首个 carry 候选才查（fasttrack-only 拍零成本）
	gate := r.loadCellGate(ctx)
	nav := &shapeGateNavLazy{}
	cd := 300.0
	if v, err := r.cfg.GetFloat("lifecycle.reject_cooldown_s"); err == nil && v > 0 {
		cd = v
	}
	for i, c := range cs {
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second): // sched-exempt-ok：venue 限速节流等待（openLive 同径——非轮询）
			}
		}
		// O-52777 spec-12 一策略一仓：onset 族名下任一 closed 仓=本信号期
		// 入场权已消费——不再开仓+retired（reason=最近平仓 trigger_kind）。
		if r.onsetRetireIfClosed(ctx, c.spec) {
			continue
		}
		// 进入条件判词——armed≠open：信号续存才开仓（族判词同源
		// entryCondition——dir 族=最新 eval 仍 proposed∧72h 内）。
		entryOK, entryWhy := r.entryCondition(ctx, c.spec.InstID, c.spec.Template,
			c.spec.Direction, c.refAPR)
		if !entryOK {
			r.rej.Inc("entry_cond_defer")
			log.Printf("[lifecycle] probe #%d %s 开仓延评：%s", c.spec.StrategyRef, c.spec.InstID, entryWhy)
			continue
		}
		// O-79253：funding_flip 适用族三口同读——若收租命题族经 probe 径
		// 开仓，寿命判与 openLive/guard 同注册表同口径；dir 方向族不入此闸。
		if execfam.FundingFlip(c.spec.Template) {
			if ok, why := r.lifetimeOK(ctx, c.spec); !ok {
				r.denyAt[c.spec.StrategyRef] = time.Now()
				log.Printf("[lifecycle] probe 策略 %d %s 开闸拒——%s", c.spec.StrategyRef, c.spec.InstID, why)
				continue
			}
		}
		var rounds int
		if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_position
			WHERE strategy_ref=$1 AND opened_at>now()-interval '1 hour'`,
			c.spec.StrategyRef).Scan(&rounds); err != nil {
			r.rej.Inc("write_err")
			continue
		}
		if r.denyAt != nil && time.Since(r.denyAt[c.spec.StrategyRef]) < time.Duration(cd*float64(time.Second)) {
			continue
		}
		if rounds >= 3 {
			r.rej.Inc("oscillation_fuse")
			log.Printf("ALERT [lifecycle] probe 策略 %d %s 1h 内 %d 轮开平——振荡保险丝熔断降级", c.spec.StrategyRef, c.spec.InstID, rounds)
			if terr := Transition(ctx, r.pool, c.spec.StrategyRef, "degraded",
				"同键开平振荡保险丝——1h 内 ≥3 轮开平降级待复盘", false); terr != nil {
				r.rej.Inc("write_err")
			}
			continue
		}
		// O-70650 死亡循环闸：guard 杀仓冷却窗内禁重开（openLive 同闸同键）。
		if !r.guardKillCooldownOK(ctx, c.spec.StrategyRef) {
			r.rej.Inc("guard_kill_cooldown")
			continue
		}
		if c.cls == "carry" {
			// O-70590：收租轨真仓并发帽（懒计数——在持仓 probe 数≥帽
			// 本候选让位；读败按零计同 probeFasttrackCount 先例）。
			if carryOpen < 0 {
				carryOpen = 0
				var n int
				if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy s
					WHERE s.state='probe' AND s.template_ref = ANY($1) AND EXISTS(
						SELECT 1 FROM fin_position p WHERE p.strategy_ref=s.id AND p.state<>'closed')`,
					carryOpenTmpls).Scan(&n); err == nil {
					carryOpen = n
				}
			}
			if int64(carryOpen) >= carry.maxProbeOpen {
				r.rej.Inc("carry_probe_cap")
				continue
			}
			carryOpen++ // 本拍中签占槽（后置闸拦=槽漏向保守向同 allotFasttrack 语义）
		}
		if !gate.allow(r, c.spec) {
			continue
		}
		if ok, why := r.shapeGateBlock(ctx, fmt.Sprintf("strategy=#%d", c.spec.StrategyRef),
			c.spec.Template, c.spec.NotionalUSD, nav); !ok {
			log.Printf("[lifecycle] probe 策略 %d %s 开仓闸拦：形态闸——%s", c.spec.StrategyRef, c.spec.InstID, why)
			continue
		}
		// O-99830：决策时点证据快照随仓落账（entryCondition 判词原词入快照）。
		c.spec.EvidenceSnap = r.decisionEvidence(ctx, c.spec, entryWhy)
		eid, err := r.op.Open(ctx, c.spec)
		if err != nil {
			var banned int
			if be := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_untradeable
				WHERE inst_id=$1`, c.spec.InstID).Scan(&banned); be == nil && banned > 0 {
				r.rej.Inc("blacklist_retire")
				if terr := Transition(ctx, r.pool, c.spec.StrategyRef, "retired",
					"venue_untradeable:blacklisted 开仓败命中黑名单——退役不重试", false); terr != nil {
					r.rej.Inc("write_err")
				}
				continue
			}
			r.rej.Inc("open_failed")
			log.Printf("[lifecycle] WARN probe 策略 %d 开仓败（%v exec_id=%d）——事件续试", c.spec.StrategyRef, err, eid)
			continue
		}
		r.noteProbeOpen(ctx, c.spec, eid, c.cls)
		if c.cls == "carry" {
			log.Printf("[lifecycle] probe 策略 %d %s 收租轨开仓成 exec_id=%d notional=%.2f（执行成本实测供给——carryLiveGate 实收证据源）",
				c.spec.StrategyRef, c.spec.InstID, eid, c.spec.NotionalUSD)
		} else {
			log.Printf("[lifecycle] probe 策略 %d %s fasttrack 开仓成 exec_id=%d notional=%.2f",
				c.spec.StrategyRef, c.spec.InstID, eid, c.spec.NotionalUSD)
		}
	}
}

// noteProbeOpen probe 直通开仓决策行（noteLiveOpen 同构——reason 标
// probe 态不冒 live 名；MoneyFacts 实现基线件同吃）。cls=""=fasttrack
// 直通原样；cls="carry"=O-70590 收租轨真仓（payload 载 evidence_class
// 不冒 fasttrack 名）。
func (r *Runner) noteProbeOpen(ctx context.Context, spec OpenSpec, execID int64, cls string) {
	payload := map[string]any{
		"exec_id": execID, "inst_id": spec.InstID, "template": spec.Template,
		"direction": spec.Direction, "notional_usd": spec.NotionalUSD,
		"venue": spec.Venue}
	if cls == "carry" {
		payload["evidence_class"] = "carry"
	} else {
		payload["fasttrack"] = true
	}
	for k, v := range decision.MoneyFacts(ctx, r.pool, spec.StrategyRef, 0) {
		payload[k] = v
	}
	reason := fmt.Sprintf("probe fasttrack 开仓成 exec_id=%d（入场条件到点+执行侧闸全过——%s notional=%.0f）",
		execID, spec.InstID, spec.NotionalUSD)
	if cls == "carry" {
		reason = fmt.Sprintf("probe 收租轨开仓成 exec_id=%d（入场条件到点+执行侧闸全过——%s notional=%.0f；O-70590 执行成本实测供给）",
			execID, spec.InstID, spec.NotionalUSD)
	}
	decision.WriteEsc(ctx, r.pool, decision.Row{
		Domain: "fin", Actor: "lifecycle", RefID: strconv.FormatInt(spec.StrategyRef, 10),
		Action:  "open",
		Reason:  reason,
		Payload: payload})
}
