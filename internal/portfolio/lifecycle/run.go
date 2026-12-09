package lifecycle

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/events"
	"o/internal/platform/execfam"
	"o/internal/platform/legset"
	"o/internal/platform/opschain"
	"o/internal/platform/rejects"
	"o/internal/platform/roster"
	"o/internal/portfolio/hunger"
)

var critKeys = []string{
	"invest.lifecycle.paper_min_hours", "invest.lifecycle.paper_min_net_usd",
	"invest.lifecycle.paper_max_dd_usd", "invest.lifecycle.live_switch",
	"invest.paper.notional_usd",
}

// Runner 命官岗：提案→paper 开户→虚拟结算→判据晋升→live 开仓消费（T-0050）+饥饿感知拍（T-0378——T-0376 自治环末件入岗）。
type Runner struct {
	pool          *pgxpool.Pool
	denyAt        map[int64]time.Time // T-0136 ③拒放冷窗（策略→最近拒放戳）
	frictionAt    time.Time           // T-0521 摩擦回灌 6h 节拍闸
	lessonStatsAt time.Time           // O-38942 族尸统计面刷新节流戳
	cfg           *config.Client
	op            Opener
	rej           *rejects.Door
	sensor        hungerSensor        // 饥饿感知器（hunger.go 缝定义——默认实件，桩测面覆写）
	chainV        opsChainVerifier    // 验链器（hunger.go 缝定义——T-0386 同槽拍，桩测面覆写/置零即跳）
	drillCh       chan drillJob       // 工单#45468：probe 演习凭据产线队列（drillfeed.go）
	drillMu       sync.Mutex          // drillAt 节流图互斥（scan 拍/慢拍共踢）
	drillAt       map[int64]time.Time // 策略→最近入队戳（机械败重试节流锚）
	drillFn       DrillFunc           // 演习缝（nil=产线让位——AttachDrillFeed 注入制）
}

func NewRunner(pool *pgxpool.Pool, cfg *config.Client) *Runner {
	return &Runner{pool: pool, denyAt: map[int64]time.Time{}, cfg: cfg,
		drillCh: make(chan drillJob, 32), drillAt: map[int64]time.Time{},
		rej: rejects.New("lifecycle", "illegal_transition", "missing_criteria", "write_err", "live_switch_off", "open_failed", "template_blocked", "xvenue_open_forbidden", "xvenue_sub_leg", "blacklist_retire",
			"riskunit_shadow", "riskunit_shadow_no_runit",
			"facts_missing", "missing_param", "oscillation_fuse", "dcd_quote_missing", "dcd_spot_stale", "basis_mark_stale",
			"exec_drill_missing", "exec_drill_failed", "exec_cell_hold",
			"exec_drill_unshaped", "exec_drill_err",
			"conf_lb_fail", "entry_cond_defer", "dir_mark_stale", "inst_form_mismatch",
			"grid_bot_owned", "xvenue_cfd_venue_missing",
			"stake_yield_stale", "cmc_swap_stale", "paper_control_only", "grid_paper_evidence_missing", "grid_paper_bars_missing",
			"carry_exec_evidence", "carry_probe_cap", "guard_kill_cooldown"), // O-70590 收租轨拦词：probe→live 真仓执行成本实证未过/carry probe 并发帽让位；O-70650 guard 杀仓冷却窗拦词 // O-41370：grid_bot_owned=grid_spot 开仓消费面归 okxgrid.Runner——openLive 跳过计数；xvenue_cfd_venue_missing=O-41383 名册零活 CFD 户 pair skip 计数 // 工单#21612：stake-carry 双腿率缺/陈让位拦词 // T-0521 毕业闸判词拒因；exec_drill_unshaped=#15291 消费域收窄拦词、exec_drill_err=#15292 断库上抛拒因；dir_mark_stale=方向面 MTM 价缺/陈让位（棒1）；inst_form_mismatch=#15943 inst 构型不配族拦词
		sensor: hunger.New(pool, cfg),
		chainV: opschain.New(pool)}
}

func (r *Runner) Run(ctx context.Context, errc chan<- error) {
	if err := roster.Register(ctx, r.pool, "命官", "portfolio", "生命周期官", nil); err != nil {
		errc <- fmt.Errorf("命官 register: %w", err)
		return
	}
	go roster.BeatLoop(ctx, r.pool, "命官", 30*time.Second, errc)
	go r.hungerLoop(ctx)         // T-0378：饥饿感知拍（BeatLoop 同款 ctx 界内协程——非野径）
	go r.minerLoop(ctx)          // T-0385：教训矿工拍（同正径——12h 慢拍独立槽）
	go r.replayLoop(ctx)         // O-70780：历史单复盘拍（同正径——24h 日级慢拍独立槽）
	go r.paramIntakeLoop(ctx)    // #23296：裁定参数包进气道拍（同正径——5min 慢拍独立槽）
	go r.riskunitShadowLoop(ctx) // O-54602：风险单位 shadow 旁路拍（同正径——60min 慢拍独立槽）
	go r.intakeCapLoop(ctx)      // O-68300：WIP帽背压探针拍（同正径——15min 慢拍独立槽）
	go r.btcWatchLoop(ctx)       // O-70350：BTC决策点阈值升件探针拍（同正径——5min 慢拍独立槽）
	go r.reflexArcLoop(ctx)      // O-69090：反射弧停件拍（同正径——1min 快拍独立槽，机器反射弧秒级语义）
	r.drillFeedStart(ctx)        // 工单#45468：probe 演习凭据产线（scan 拍踢+慢拍兜底）
	// 事件化（T-0048：周期环拆——策略/评估卡行变 ev_strategy/ev_eval 驱动）。
	events.ListenLoop(ctx, r.pool, "lifecycle",
		[]string{"ev_strategy", "ev_eval"}, r.scan)
}
func (r *Runner) getF(key string) (float64, error) { return r.cfg.GetFloat(key) }

// criteria 全键读（缺任一键=fail-closed 整拍停——判据不虚构）。
func (r *Runner) criteria() (minH, minNet, maxDD, notional float64, liveSw bool, err error) {
	if minH, err = r.getF(critKeys[0]); err != nil {
		return
	}
	if minNet, err = r.getF(critKeys[1]); err != nil {
		return
	}
	if maxDD, err = r.getF(critKeys[2]); err != nil {
		return
	}
	if notional, err = r.getF(critKeys[4]); err != nil {
		return
	}
	liveSw, err = r.cfg.GetBool(critKeys[3])
	return
}

// scan 一拍：①fin_proposed 提案→paper 开户 ②paper 吃 funding 新行虚拟记账
// ③paper 满判据→probe 迁移留痕（live 仍闸下——本票止于 probe）。
func (r *Runner) scan(ctx context.Context) error {
	minH, minNet, maxDD, notional, liveSw, err := r.criteria()
	if err != nil {
		r.rej.Inc("missing_criteria")
		return fmt.Errorf("lifecycle 判据缺位 fail-closed: %w", err)
	}
	if err := r.retireEvalRejected(ctx); err != nil {
		return err
	}
	if err := r.retireStaleProposed(ctx); err != nil {
		return err
	}
	if err := r.retireStaleDegraded(ctx); err != nil {
		return err
	}
	if err := r.retireStalePaper(ctx); err != nil { // T-0286：paper 墓碑锁解锁——领取前释放同键槽
		return err
	}
	r.retireLessonMine(ctx)                          // fin_0172：退役验尸产线——本拍新死同拍入经济矿（非致命径自含败）
	r.lessonStatsRefresh(ctx)                        // O-38942：族尸统计面节流刷新（非致命径自含败）
	if time.Since(r.frictionAt) > frictionCalEvery { // T-0521：实绩回灌 6h 拍（败不阻开户拍）
		if err := r.frictionCalibrate(ctx); err != nil {
			log.Printf("[lifecycle] friction 校准拍败: %v", err)
		}
		r.frictionAt = time.Now()
	}
	if err := r.admitProposals(ctx, notional, minH, minNet, maxDD); err != nil {
		return err
	}
	if err := r.dcdPaperAccounting(ctx); err != nil {
		log.Printf("[lifecycle] dcd paper 记账败: %v", err)
	}
	if err := r.basisPaperAccounting(ctx); err != nil {
		log.Printf("[lifecycle] basis paper 记账败: %v", err) // T-0216 返修①：basis 族记账面补装（非致命——记账败不拖开户/晋升拍）
	}
	if err := r.gridPaperAccounting(ctx); err != nil { // O-70410：非致命位同族惯例
		log.Printf("[lifecycle] grid paper 撮合记账败: %v", err)
	}
	if err := r.paperAccounting(ctx); err != nil {
		return err
	}
	if err := r.xvenueSwapAccounting(ctx); err != nil {
		log.Printf("[lifecycle] xvenue mt5 腿 swap 记账败: %v", err) // T-0377：记账败不拖开户/晋升拍（basis 同款非致命位）
	}
	if err := r.dirPaperAccounting(ctx); err != nil {
		log.Printf("[lifecycle] 方向 paper MTM 记账败: %v", err) // 棒1：方向族 MTM+出场面（同款非致命位）
	}
	if err := r.stakeCarryAccounting(ctx); err != nil {
		log.Printf("[lifecycle] stake-carry paper 记账败: %v", err) // 工单#21612：双腿计息记账臂（同款非致命位）
	}
	if err := r.promote(ctx, minH, minNet, maxDD, liveSw); err != nil {
		return err
	}
	// ④ live 开仓消费（T-0050 首仓序④——无未平仓行的 live 行过 Opener 缝）。
	r.openLive(ctx)
	r.openProbe(ctx)     // O-41014：fasttrack probe 小仓消费面（armed≠open——执行侧闸全继承）
	r.drillFeedKick(ctx) // 工单#45468：本拍 probe 缺凭据候选入队（产线供件非阻塞）
	return nil
}

// admitProposals 模板门闸读执行径族册——o/internal/platform/execfam 唯一
// 真源（T-0124 模板门闸——无 executor 的模板提案不晋升，留 fin_proposed 待
// executor 票；T-0330：册归并 execfam 与评估侧前置拒同读，扩族单点登记）。

// admitProposals 新提案开户（state=paper；criteria 快照入行——判据代次留痕；
// 模板门闸：join fin_opp_eval 取模板，无 paper 径族拦下不建策略）。
func (r *Runner) admitProposals(ctx context.Context, notional, minH, minNet, maxDD float64) error {
	rows, err := r.pool.Query(ctx, `SELECT p.id,p.inst_id,p.direction,e.template,p.eval_id,p.net_apr,
		COALESCE(t.venue,'okx'),
		(e.evidence->>'signal_age_bars')::int,
		(e.evidence->>'signal_age_known')::boolean,
		p.hypothesis_ref
		FROM fin_proposal p
		JOIN fin_opp_eval e ON e.id=p.eval_id
		LEFT JOIN fin_opp_template t ON t.template=e.template
		WHERE p.state='fin_proposed' AND NOT EXISTS(
			SELECT 1 FROM fin_strategy s WHERE s.proposal_ref=p.id)`)
	if err != nil {
		return err
	}
	var ps []admitProp
	for rows.Next() {
		var x admitProp
		if err := rows.Scan(&x.id, &x.inst, &x.dir, &x.tmpl, &x.evalID, &x.netApr, &x.venue,
			&x.ageBars, &x.ageKnown, &x.hypRef); err != nil {
			rows.Close()
			return err
		}
		ps = append(ps, x)
	}
	rows.Close()
	blocked := map[string]int{}
	rules := r.loadAdmitBlockRules(ctx) // fin_0175:canon 落规约行=机器闸(lethal 簇禁再喂——劝变闸)
	nav := &shapeGateNavLazy{}          // #26436 判例#1形态闸：本金线本拍懒读（bounded 直过零 DB 成本）
	// O-41014 fasttrack 直通阈件+在册并发基线（enabled 缺/坏=关走 paper）。
	ft := fasttrackLoad(r.cfg.GetFloat, r.cfg.GetBool, r.cfg.GetInt)
	if ft.enabled {
		ft.open = r.probeFasttrackCount(ctx)
	}
	omax := r.onsetMaxAge() // O-52777 新鲜阈——准入闸与槽位分配同读一键
	// O-52777 spec-8：槽位无偏分配前置一拍——合格候选按 FNV-1a(id) 序
	// 取前 K（禁 id 序=inst 字典序偏置）；未中签者照常开 paper 对照簿。
	ftWin := ft.allotFasttrack(ps, omax)
	for _, x := range ps {
		if admitBlocked(rules, x.tmpl, x.inst, x.dir) {
			blocked["econ_rule:"+x.tmpl]++
			continue // 规约在拦——提案留 fin_proposed,active=false 撤规复进
		}
		if !execfam.Has(x.tmpl) {
			blocked[x.tmpl]++
			continue // executor 缺席=看见了做不了——提案留 proposed（模板门闸，T-0124）
		}
		if !legset.InstFitOK(x.tmpl, x.inst) {
			blocked[x.tmpl+"/inst形不符"]++
			continue // inst 构型不合族腿构型=看见了做不了——提案留 proposed（工单#15943：DCD 期权形误进 funding-hedge 实证）
		}
		if onsetEntryTmpl[x.tmpl] && !x.fresh(omax) {
			blocked["not_fresh:"+x.tmpl]++
			continue // O-52777 spec-6：信号期不鲜（龄未知∨超阈）——不开户,
			// 提案留 fin_proposed 由陈旧退役径回收（纵深第二层,研究臂已前置过滤）
		}
		isFT := ftWin[x.id] // O-41014/O-52777：白名单∧槽中签→probe 直通
		mn := notional      // paper 径 notional 原样；直通=阈件小仓
		if isFT {
			mn = ft.notional
		}
		// O-54613 B2 风险单位帽——active 段（dry 反事实拍 225 行判读零
		// 误伤后开闸）：f_active 键缺=照旧 no_f_active 行;键在→帽裁量,
		// n_cap<1 单位=拒开留 fin_proposed（只缩不放——低帽原样）。
		if rc := r.riskcapGate(ctx, x, mn, isFT); rc.Reject {
			blocked["riskunit_cap:"+x.tmpl]++
			continue
		} else {
			mn = rc.Eff
		}
		if ok, why := r.shapeGateBlock(ctx, fmt.Sprintf("proposal=#%d", x.id), x.tmpl, mn, nav); !ok {
			blocked["shape_gate:"+x.tmpl]++
			log.Printf("[lifecycle] 提案 #%d %s 形态闸拦：%s（留 fin_proposed 待判据面自解/业主处置）", x.id, x.tmpl, why)
			continue // #26436 判例#1：leveraged/funded 未过保证金面审——越本金线已由闸内升件记案
		}
		if r.deadSigSuppress(ctx, x.id, x.tmpl, x.inst, x.dir) {
			continue // O-38942 尸签抑制——提案已 fin_retired+「教训消费」审计行（非门闸拦——不入 blocked/template_blocked 计）
		}
		if x.tmpl == "xvenue-carry" {
			if err := r.admitXvenuePair(ctx, x.id, x.inst, x.dir, notional, minH, minNet, maxDD, x.hypRef); err != nil {
				r.rej.Inc("write_err")
				return err
			}
			continue // 跨所双腿径（T-0144——主从策略对，proposal_ref 同引）
		}
		state := "paper"
		if isFT {
			state = "probe" // O-41014 直通——跳 paper 证明窗（执行侧闸原样不越）
		}
		if _, err := r.commitMint(ctx, x, state, mn, isFT, minH, minNet, maxDD); err != nil {
			return err // 同键吸收=armed 复用（commitMint 内已回写——主径无续作）
		}
	}
	if len(blocked) > 0 {
		r.rej.Inc("template_blocked")
		log.Printf("[lifecycle] 门闸拦下 %+v（executor 缺∨econ_rule 规约在拦——提案留 fin_proposed）", blocked)
	}
	return r.retireStaleArmed(ctx)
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
