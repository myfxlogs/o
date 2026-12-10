// opener.go —— live 策略开仓消费面（T-0050 首仓序④）：fin_strategy state='live'
// 且无未平仓行 → Opener 缝开仓（cmd 装配=gate.Check→BuildLegs→Runner.Execute
// 与 openfirst 同码径——投资域不反向依赖交易/风控域，guard.Executor 先例）。
// 幂等=fin_position 行（开成即有行=不再开）；事件驱（ev_strategy/ev_eval NOTIFY，
// T-0048 脊）零轮询。
package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"o/internal/platform/execfam"
)

// OpenSpec live 开仓规格（funding-hedge 模板：direction=short_perp_long_spot）。
type OpenSpec struct {
	StrategyRef int64
	Venue       string
	InstID      string // SWAP 键（BTC-USDT-SWAP）——现货腿装配层派生
	Direction   string
	NotionalUSD float64
	Template    string // 模板族（T-0160：dcd_call 走 DCD 执行面非双腿原子径）
	// O-99830 决策时点证据快照（decidev.go 组装）——透传执行面落
	// fin_position.reason_kv.decision_evidence；空=未组（演习/旧径）。
	EvidenceSnap json.RawMessage
}

// Opener 开仓执行缝（未接线=nil fail-closed 不开——禁无闸直开）。
type Opener interface {
	Open(ctx context.Context, spec OpenSpec) (execID int64, err error)
}

// AttachOpener 挂开仓缝（cmd 装配层接线）。
func (r *Runner) AttachOpener(o Opener) *Runner { r.op = o; return r }

// openLive live 策略开仓拍：无未平仓行的 live 行逐个过缝。败=计数+log 不炸
// 事件主径（下帧事件续试——ev_strategy 行变才触发，无热环）。
func (r *Runner) openLive(ctx context.Context) {
	if r.op == nil {
		return // 未接线=无消费面（cmd 未挂——禁开）
	}
	rows, err := r.pool.Query(ctx, `SELECT s.id, s.inst_id, s.direction, s.notional_usd, COALESCE(s.venue,'okx'), s.template_ref
		FROM fin_strategy s
		WHERE s.state='live' AND NOT EXISTS (
			SELECT 1 FROM fin_position p WHERE p.strategy_ref=s.id AND p.state<>'closed')`)
	if err != nil {
		r.rej.Inc("write_err")
		return
	}
	type cand struct {
		spec OpenSpec
	}
	var cs []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.spec.StrategyRef, &c.spec.InstID, &c.spec.Direction,
			&c.spec.NotionalUSD, &c.spec.Venue, &c.spec.Template); err != nil {
			rows.Close()
			r.rej.Inc("write_err")
			return
		}
		cs = append(cs, c)
	}
	rows.Close()
	gate := r.loadCellGate(ctx) // T-0461 armed→open 格凭据闸（判位=r.op.Open 前）
	nav := &shapeGateNavLazy{}  // #26436 判例#1形态闸：本金线懒读（bounded 直过零 DB 成本）
	for i, c := range cs {
		if i > 0 { // T-0208②：venue 限速节流——quote+trade 双调用扇出 1s/策略拍（429 洪泛根修；sched-exempt-ok 执行节流非轮询）
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second): // sched-exempt-ok：venue 限速节流等待（非轮询——429 洪泛根修）
			}
		}
		// T-0145：xvenue-carry 副腿行（venue='mt5'）永不独立开仓——同仓由主行
		// 一次建成（独立开=裸腿事故源）；跳过计数静默非异常。主行落缝。
		if c.spec.Template == "xvenue-carry" && c.spec.Venue != "okx" {
			r.rej.Inc("xvenue_sub_leg")
			continue
		}
		// O-41370：grid_spot「开仓」=venue 原生 bot 拉起非腿执行——消费面
		// 归 okxgrid.Runner.launchGate（live_switch 业主首闸+fin_bot_order
		// 簿记），op.Open 腿径对 bot 族不适用（误走=双腿原子径开错仓）。
		if c.spec.Template == "grid_spot" {
			r.rej.Inc("grid_bot_owned")
			continue
		}
		// O-52777 spec-12 一策略一仓：onset 族名下任一 closed 仓=本信号期
		// 入场权已消费——不再开仓+retired（reason=最近平仓 trigger_kind）。
		if r.onsetRetireIfClosed(ctx, c.spec) {
			continue
		}
		// T-0103 ③同键振荡保险丝：1h 内开平轮次 ≥3=判据分裂振荡兜底——
		// 降级+告警，不再喂下一轮（#1662 每分钟开平刷费实证）。
		var rounds int
		if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_position
			WHERE strategy_ref=$1 AND opened_at>now()-interval '1 hour'`,
			c.spec.StrategyRef).Scan(&rounds); err != nil {
			r.rej.Inc("write_err")
			continue
		}
		cd := 300.0 // T-0136 ③拒放冷窗（缺省秒，lifecycle.reject_cooldown_s 热启）
		if v, err := r.cfg.GetFloat("lifecycle.reject_cooldown_s"); err == nil && v > 0 {
			cd = v
		}
		if r.denyAt != nil && time.Since(r.denyAt[c.spec.StrategyRef]) < time.Duration(cd*float64(time.Second)) {
			continue // T-0136 ③冷窗（窗内拒放出口前移——拒因出口全位写戳）
		}
		if rounds >= 3 {
			r.rej.Inc("oscillation_fuse")
			log.Printf("ALERT [lifecycle] 策略 %d %s 1h 内 %d 轮开平——振荡保险丝熔断降级", c.spec.StrategyRef, c.spec.InstID, rounds)
			if terr := Transition(ctx, r.pool, c.spec.StrategyRef, "degraded",
				"同键开平振荡保险丝——1h 内 ≥3 轮开平降级待复盘", false); terr != nil {
				r.rej.Inc("write_err")
				log.Printf("ALERT [lifecycle] 策略 %d 振荡降级败: %v", c.spec.StrategyRef, terr)
			}
			continue
		}
		// O-70650 死亡循环闸：guard 杀仓冷却窗内禁重开（环境未证已变——
		// #293-295 <15min 三连处决空转烧费实证；窗=lifecycle.guard_kill_
		// cooldown_s 缺省 8h=一结算窗）。
		if !r.guardKillCooldownOK(ctx, c.spec.StrategyRef) {
			r.rej.Inc("guard_kill_cooldown")
			continue
		}
		// T-0202：funding 闸按模板域生效——lifetimeOK/breakevenOK 钦定语义
		// =funding_flip 适用族（纯收租命题）专属；dcd_call/dir 等无收租命题
		// 模板跳闸（模板域错配=全谱 live 零开仓/开即秒平病灶根治）。
		// T-0392/O-79253：族属判据归并 execfam.FundingFlip 唯一真源（openLive/
		// openProbe/guard 三口同读——本地清单删除防双源漂移）。
		if execfam.FundingFlip(c.spec.Template) {
			// T-0103 ①开平判据对偶化：开仓评估含「预测持仓寿命 ≥ 最短窗」——
			// 平闸 funding 翻面判据（latest+next 双口径）开时同测：开即翻=
			// 寿命低于一个结算窗=开闸拒，fin_opp_eval 落 rejected/lifetime_below_min。
			if ok, why := r.lifetimeOK(ctx, c.spec); !ok {
				r.denyAt[c.spec.StrategyRef] = time.Now()
				log.Printf("[lifecycle] 策略 %d %s 开闸拒——%s", c.spec.StrategyRef, c.spec.InstID, why)
				continue
			}
			// T-0111 ①回本窗判据：预期 carry（持有上限内）≥ 往返摩擦×1.5 不满足
			// =拒开（fin_opp_eval rejected/breakeven_beyond_hold——「72h 开闸制
			// 度性亏损」根修；T-0103 对偶同位判）。
			// T-0145 豁免：xvenue-carry 跳本闸——成本模型=okx 双腿专用，跨所
			// eval 已四件分解过阈，重复闸=双计成本误杀；funding 翻面判仍守。
			if c.spec.Template != "xvenue-carry" {
				if ok, why := r.breakevenOK(ctx, c.spec); !ok {
					r.denyAt[c.spec.StrategyRef] = time.Now()
					log.Printf("[lifecycle] 策略 %d %s 开闸拒——%s", c.spec.StrategyRef, c.spec.InstID, why)
					continue
				}
			}
		}
		if !gate.allow(r, c.spec) { // T-0461 格凭据未绿 hold
			continue
		}
		if ok, why := r.shapeGateBlock(ctx, fmt.Sprintf("strategy=#%d", c.spec.StrategyRef), c.spec.Template, c.spec.NotionalUSD, nav); !ok {
			log.Printf("[lifecycle] 策略 %d %s live 开仓闸拦：形态闸——%s（滞留 live 待判据面自解/业主处置）", c.spec.StrategyRef, c.spec.InstID, why)
			continue // #26436 判例#1：leveraged/funded 未过保证金面审——越本金线已由闸内升件记案
		}
		// O-99830：live 径亦落决策时点快照（晋升后直开无 entryCondition
		// 判词——判词位如实载 live 径语义）。
		c.spec.EvidenceSnap = r.decisionEvidence(ctx, c.spec,
			"live径（晋升后直开——无entryCondition判词）")
		eid, err := r.op.Open(ctx, c.spec)
		if err != nil {
			// T-0147 拦截前周期重试闸（防御纵深第二层）：开仓败命中黑名单
			// inst→直接退役不重试（防存量漏网形复发——黑名单在册=终局事实，
			// 周期续试=风暴复发温床）。
			var banned int
			if be := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_untradeable
				WHERE inst_id=$1`, c.spec.InstID).Scan(&banned); be == nil && banned > 0 {
				r.rej.Inc("blacklist_retire")
				if terr := Transition(ctx, r.pool, c.spec.StrategyRef, "retired",
					"venue_untradeable:blacklisted 开仓败命中黑名单——退役不重试", false); terr != nil {
					r.rej.Inc("write_err")
				}
				log.Printf("[lifecycle] 策略 %d %s 命中黑名单——退役不重试（终局）", c.spec.StrategyRef, c.spec.InstID)
				continue
			}
			r.rej.Inc("open_failed")
			log.Printf("[lifecycle] WARN 策略 %d 开仓败（%v exec_id=%d）——事件续试", c.spec.StrategyRef, err, eid)
			continue
		}
		r.noteLiveOpen(ctx, c.spec, eid) // T-0415：live 开仓=open 决策行（decide.go）
		log.Printf("[lifecycle] 策略 %d %s live 开仓成 exec_id=%d notional=%.2f",
			c.spec.StrategyRef, c.spec.InstID, eid, c.spec.NotionalUSD)
	}
}
