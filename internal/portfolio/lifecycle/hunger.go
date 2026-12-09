// hunger.go —— 饥饿感知拍接线（T-0378——T-0376 自治环末件入岗）：
// internal/portfolio/hunger 死件激活径。独立 ticker 节拍非挂 scan——
// 饥饿态=零提案零策略变=ev_strategy/ev_eval 恰好静默，事件拍在最需
// 检测时结构性失明（SilentWatch 看门拍同构先例）。Detect 先于 Respond
// 每拍至多一响（窗口判据 Detect 内部已带）；败=log+升件自报行，不拖
// 事件主拍（T-0369 容错必报——非仅 stderr）。拍壳语义对形 tools/hungertick。
package lifecycle

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"o/internal/platform/opschain"
	"o/internal/portfolio/hunger"
)

// hungerSensor 饥饿感知缝（T-0378——签名对形 hunger.Sensor；桩测覆写锚）。
// T-0384：ProbeFamilies 族级沉默探针同缝入拍（Detect 同槽省协程）。
// T-0385：MineLessons 教训矿工同缝——独立 minerLoop 12h 慢拍槽。
// T-0392/T-0394：ProbeLegCoverage 腿-行情覆盖+ProbeDeps 依赖对活性枚举探针同缝——探针族同槽入拍。
// T-0410：ProbeFeedStale 日历 feed 死闸同缝——探针族同槽入拍。
// 工单#25803：ProbeDeployWatch deploy_watch 心跳看门狗同缝——同款隔离位。
type hungerSensor interface {
	Detect(ctx context.Context) (*hunger.Report, error)
	Respond(ctx context.Context, rep *hunger.Report) ([]hunger.StepResult, error)
	ProbeFamilies(ctx context.Context) error
	ProbeLegCoverage(ctx context.Context) error
	ProbeDeps(ctx context.Context) error
	ProbeFeedStale(ctx context.Context) error
	ProbeKlineStale(ctx context.Context) error
	ProbeOpenDrought(ctx context.Context) error
	ProbeLiveDrought(ctx context.Context) error // O-35729：live 终局断流（各段活≠全链活——终局段无盯补盯）
	ProbeWorkerCloseout(ctx context.Context) error
	ProbeDeployWatch(ctx context.Context) error
	ProbeUnitDrift(ctx context.Context) error
	ProbeNerveCensus(ctx context.Context) error // O-69100：本体觉普查账（登记册×末搏→fin_nerve_census）
	ProbeNervePulse(ctx context.Context) error  // O-69100：脉象watchdog（末拍census判读→crit升件/noncrit观测）
	ProbeAuditCanary(ctx context.Context) error
	ProbeDeskOrphan(ctx context.Context) error
	ProbeBreedStall(ctx context.Context) error         // O-39330：candidate 族卡零产出断流（注册→臂建无主转换感知器）
	ProbeDeskLifecycle(ctx context.Context) error      // O-39400：票桌生命周期（交付实据销/前提死亡/陈腐衰减阀）
	ProbeDecompWatch(ctx context.Context) error        // O-39480：已部署分解眼（bot/paper 正分量∧负件吞噬）
	ProbeOppCensus(ctx context.Context) error          // O-39480：机会面普查眼（inst×机制矩阵→fin_opp_map+升件）
	ProbeIdleVerdictGate(ctx context.Context) error    // O-36962：有理闲置判词缺停泊基线=不合格件闸
	ProbeDispatchStarve(ctx context.Context) error     // O-48093：派发道认领超时哨（dispatchable票龄>阈→dispatch_starved升件）
	ProbeConstructionStarve(ctx context.Context) error // O-69700：在制死亡判官（worktree五连判→construction_starved升件+全景量表）
	ProbeDispatchStale(ctx context.Context) error      // O-70580：派发超龄守望（lifecycle dispatchable未领票龄>阈→派发超龄升件，valence随龄三档爬坡）
	ProbePositionAttr(ctx context.Context) error       // O-70600：订单归因守望（cutoff后开/平侧归因缺席→reason_missing升件——落地≠生效机械验收）
	ProbeReflexArc(ctx context.Context) error          // O-69090：反射弧枚举表驱动停件（失血型急症破门——枚举外零火力）
	ProbeIntakeCap(ctx context.Context) error          // O-68300：WIP帽背压探针（在飞支>3→intake_freeze信号行——15min独立槽非本拍）
	ProbeBtcResumeWatch(ctx context.Context) error     // O-70350：BTC决策点阈值升件探针（hedge.paused∧触价→升件——5min独立槽非本拍）
	MineLessons(ctx context.Context) (int, error)
	ReplayOrders(ctx context.Context) (*hunger.ReplayReport, error) // O-70780：历史单复盘（判错→教训 pending——24h 独立槽非本拍）
}

// opsChainVerifier 验链缝（T-0386——ops_event 防篡改账验链拍挂饥饿同槽；
// 桩测覆写锚，置零=跳验链拍——桩测无池 Runner 合法同例）。
type opsChainVerifier interface {
	Verify(ctx context.Context) (*opschain.Report, error)
	ReportBreak(ctx context.Context, rep *opschain.Report) error
}

// AttachUniverse 宇宙扩件供给件注 hunger 探针（T-0416——探针读宇宙挂点：
// 与 collector ExpandSymbols/粗扫臂谱域同一供给件同读；桩 sensor 置位=
// 静默让位——桩测无实件零炸）。
func (r *Runner) AttachUniverse(fn func(ctx context.Context) ([]string, error)) *Runner {
	if s, ok := r.sensor.(*hunger.Sensor); ok {
		s.AttachUniverse(fn)
	}
	return r
}

// AttachCensus 普查公共事实供给件注 hunger 探针（O-39480——oppCensus
// 腿矩阵原料；桩 sensor 置位=静默让位同 AttachUniverse 先例）。
func (r *Runner) AttachCensus(fn func(ctx context.Context) (*hunger.CensusFacts, error)) *Runner {
	if s, ok := r.sensor.(*hunger.Sensor); ok {
		s.AttachCensus(fn)
	}
	return r
}

// hunger 拍行席别/环票号（internal/portfolio/hunger 同款口径——DM 执行环=
// 决策席，例行行携常设环票号 T-0360 同例）。
const (
	hungerSeat   = "探测席"
	hungerTicket = ""
)

// hungerBeatEvery 饥饿拍周期（var=测试面覆写锚——生产值钦定不动）。
var hungerBeatEvery = 6 * time.Hour

// hungerLoop 饥饿感知拍：BeatLoop 同款 ctx 界内协程（Run 拉起——非野径）。
// 进 ticker 前先跑一次 hungerTick——部署即首侦（T-0381：生产已饿 ~8 天，
// 首拍再等 +6h 是起表副作用非设计意图）；之后照旧 hungerBeatEvery 复拍。
func (r *Runner) hungerLoop(ctx context.Context) {
	t := time.NewTicker(hungerBeatEvery) // sched-exempt-ok 看门判定节拍（饥饿态即事件静默态——事件径结构性失明，检测器兜底非轮询拉取）
	defer t.Stop()
	r.hungerTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.hungerTick(ctx)
		}
	}
}

// hungerTick 单拍：验链拍（T-0386——先于一切每拍全链重算，断链/伪戳
// →账链断+升件自报）→族沉默探针（T-0384——先于 Detect 每拍皆测，饥饿与否
// 无关；败情自报不拖主拍）→腿覆盖探针（T-0392——同款隔离位）→依赖对
// 枚举探针（T-0394——同款隔离位）→feed 死闸（T-0410——同款隔离位）→
// 族卡断流探针（O-39330——ProbeDeskOrphan 后 Detect 前钦定位）→Detect→
// 触发即落 `饥饿` 行（拍壳同构——触发形+证据落账）→Respond 一步响应。
// 败情不上抛——本拍自身终结。
func (r *Runner) hungerTick(ctx context.Context) {
	// T-0386 验链拍同槽：全链重算纯读，断链/伪戳→账链断+升件自报；
	// 败情让位不阻主拍（ProbeFamilies 同款隔离位）。
	if r.chainV != nil {
		if rep, err := r.chainV.Verify(ctx); err != nil {
			log.Printf("[lifecycle] hungertick 验链拍败: %v", err)
			r.hungerEscalate(ctx, "opschain", err)
		} else if !rep.OK() {
			log.Printf("[lifecycle] hungertick 账链断 检出=%d 首处=%s@#%d",
				len(rep.Findings), rep.Findings[0].Kind, rep.Findings[0].ID)
			if err := r.chainV.ReportBreak(ctx, rep); err != nil {
				log.Printf("[lifecycle] hungertick 账链断自报落败（结构性限度静默退）: %v", err)
			}
		}
	}
	if err := r.sensor.ProbeFamilies(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 族沉默探针败: %v", err)
		r.hungerEscalate(ctx, "silence_probe", err)
	}
	// T-0392 腿覆盖探针同槽（ProbeFamilies 同款败情隔离位——败情让位
	// 不阻主拍；探针自身败=升件自报非静默）。
	if err := r.sensor.ProbeLegCoverage(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 腿覆盖探针败: %v", err)
		r.hungerEscalate(ctx, "legcover_probe", err)
	}
	// T-0394 依赖对枚举探针同槽（ProbeFamilies 同款败情隔离位——败情
	// 让位不阻主拍；枚举空集=探针自身败升件自报非静默）。
	if err := r.sensor.ProbeDeps(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 依赖对探针败: %v", err)
		r.hungerEscalate(ctx, "depblind_probe", err)
	}
	// T-0410 feed 死闸同槽（ProbeFamilies 同款败情隔离位——败情让位不阻主拍；探针自身败=升件自报非静默）。
	if err := r.sensor.ProbeFeedStale(ctx); err != nil {
		log.Printf("[lifecycle] hungertick feed死闸探针败: %v", err)
		r.hungerEscalate(ctx, "feedstale_probe", err)
	}
	// 工单#13065 日K死闸同槽（ProbeFeedStale 同款败情隔离位）。
	if err := r.sensor.ProbeKlineStale(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 日K死闸探针败: %v", err)
		r.hungerEscalate(ctx, "klinestale_probe", err)
	}
	// 开仓断流探针同槽（业主令直修/D案——归因卡自带升件，同款败情隔离位）。
	if err := r.sensor.ProbeOpenDrought(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 开仓断流探针败: %v", err)
		r.hungerEscalate(ctx, "opendrought_probe", err)
	}
	// 工单O-35729 live 终局断流探针同槽（ProbeOpenDrought 同款败情隔离位——
	// live 在册=0 超龄→归因卡升件，业主令「钱闲着」与管道断同格响）。
	if err := r.sensor.ProbeLiveDrought(ctx); err != nil {
		log.Printf("[lifecycle] hungertick live终局断流探针败: %v", err)
		r.hungerEscalate(ctx, "livedrought_probe", err)
	}
	// 工单O-36962 有理闲置判词质量闸同槽（同款败情隔离位——判词缺停泊
	// 基线必备字段=不合格件再升，业主令机会成本语义化验收闸）。
	if err := r.sensor.ProbeIdleVerdictGate(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 判词质量闸探针败: %v", err)
		r.hungerEscalate(ctx, "idleverdict_probe", err)
	}
	// 工单#25790 施工收口探针同槽（ProbeOpenDrought 同款败情隔离位）。
	if err := r.sensor.ProbeWorkerCloseout(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 施工收口探针败: %v", err)
		r.hungerEscalate(ctx, "closeout_probe", err)
	}
	// 工单#25803 deploy_watch 心跳看门狗同槽（同款败情隔离位——
	// timer死/服务崩/锁卡死=心跳停→deploy_watch_silent 升件）。
	if err := r.sensor.ProbeDeployWatch(ctx); err != nil {
		log.Printf("[lifecycle] hungertick deploy_watch看门狗探针败: %v", err)
		r.hungerEscalate(ctx, "deploywatch_probe", err)
	}
	// 工单#26444 建制单元差分探针同槽（同款败情隔离位——注册表差分
	// =单元死活+产出鲜度+查件死活三面）。
	if err := r.sensor.ProbeUnitDrift(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 建制单元差分探针败: %v", err)
		r.hungerEscalate(ctx, "unitdrift_probe", err)
	}
	// O-69100 本体觉双细胞同槽（同款败情隔离位——普查先落账脉象后判读,
	// census 败=脉象读旧拍让位不误报;登记册缺/空=fail-closed 升件不静默）。
	if err := r.sensor.ProbeNerveCensus(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 神经普查探针败: %v", err)
		r.hungerEscalate(ctx, "nervecensus_probe", err)
	}
	if err := r.sensor.ProbeNervePulse(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 神经脉象探针败: %v", err)
		r.hungerEscalate(ctx, "nervepulse_probe", err)
	}
	// 业主令 2026-11-21 审计雷探针同槽（同款败情隔离位——假命题升件
	// 播种+处置核实度机械量：审计/处置席「核实过」vs「橡皮章」分）。
	if err := r.sensor.ProbeAuditCanary(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 审计雷探针败: %v", err)
		r.hungerEscalate(ctx, "canary_probe", err)
	}
	// 工单O-35463 票桌孤儿池探针同槽（同款败情隔离位——rank NULL
	// 陈票聚合计数升件，池清零自销）。
	if err := r.sensor.ProbeDeskOrphan(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 票桌孤儿池探针败: %v", err)
		r.hungerEscalate(ctx, "deskorphan_probe", err)
	}
	// 工单O-39330 族卡断流探针同槽（同款败情隔离位——candidate 族卡
	// 归一名下零产出超龄→breed_stall 升件；注册→臂建无主转换感知器）。
	if err := r.sensor.ProbeBreedStall(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 族卡断流探针败: %v", err)
		r.hungerEscalate(ctx, "breedstall_probe", err)
	}
	// 工单O-39400 票桌生命周期探针同槽（同款败情隔离位——交付实据
	// 全域销+venue判死直销+策略退役升件+陈腐衰减阀单次升件）。
	if err := r.sensor.ProbeDeskLifecycle(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 票桌生命周期探针败: %v", err)
		r.hungerEscalate(ctx, "desklife_probe", err)
	}
	// 工单O-39480 探索面双细胞同槽（同款败情隔离位——decompWatcher
	// 已部署分解眼+oppCensus 机会面普查眼，感知件只述事实）。
	if err := r.sensor.ProbeDecompWatch(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 分解眼探针败: %v", err)
		r.hungerEscalate(ctx, "decomp_probe", err)
	}
	if err := r.sensor.ProbeOppCensus(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 普查眼探针败: %v", err)
		r.hungerEscalate(ctx, "oppcensus_probe", err)
	}
	// 工单O-48093 派发超时哨同槽（同款败情隔离位——dispatchable 票龄
	// 超阈未认领→dispatch_starved 升件归唤知；合并侧 landq_starved 补派发侧）。
	if err := r.sensor.ProbeDispatchStarve(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 派发超时哨探针败: %v", err)
		r.hungerEscalate(ctx, "dispstarve_probe", err)
	}
	// 工单O-69700 在制死亡判官同槽（同款败情隔离位——票生命周期
	// 四段补中段裸奔：worktree五连判全中→construction_starved 升件+
	// construction_wip 全景量表常态帧）。
	if err := r.sensor.ProbeConstructionStarve(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 在制死亡探针败: %v", err)
		r.hungerEscalate(ctx, "constarve_probe", err)
	}
	// 工单O-70580 派发超龄守望同槽（同款败情隔离位——lifecycle
	// dispatchable 未领票龄超阈→派发超龄升件三档爬坡归唤知；
	// 验收义务机械化：超龄未领以升件→领走/核销为终非 pipe 显示）。
	if err := r.sensor.ProbeDispatchStale(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 派发超龄哨探针败: %v", err)
		r.hungerEscalate(ctx, "dispstale_probe", err)
	}
	// 工单O-70600 订单归因守望同槽（同款败情隔离位——fin_position
	// cutoff后开/平侧归因缺席→reason_missing升件归唤知；「落地≠
	// 生效」验收机械化，前史豁免不追溯）。
	if err := r.sensor.ProbePositionAttr(ctx); err != nil {
		log.Printf("[lifecycle] hungertick 归因守望探针败: %v", err)
		r.hungerEscalate(ctx, "posattr_probe", err)
	}
	rep, err := r.sensor.Detect(ctx)
	if err != nil {
		log.Printf("[lifecycle] hungertick detect 败: %v", err)
		r.hungerEscalate(ctx, "detect", err)
		return
	}
	if !rep.Triggered {
		log.Printf("[lifecycle] hungertick 饱食（窗=%d天 零触发）", rep.WindowDays)
		return
	}
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,'饥饿',$2,$3)`,
		hungerSeat, hungerTicket, strings.Join(rep.Reasons, " | ")); err != nil {
		log.Printf("[lifecycle] hungertick 饥饿行落败（响应照跑——步行自落账）: %v", err)
	}
	if _, err := r.sensor.Respond(ctx, rep); err != nil {
		// 步级败情已随 hunger.Respond 逐步落 `饥饿响应` 行（logStep 在包内）；
		// 此处环级自报补 logStep 自身败情与可见性（同窗去重不暴）。
		log.Printf("[lifecycle] hungertick respond 败: %v", err)
		r.hungerEscalate(ctx, "respond", err)
	}
}

// hungerEscalate 败情自报升件行（T-0369 容错必报）：写败/LIFECYCLE-HUNGER
// 判例键，note 前缀同窗 24h 至多一行（ops_esc.sh 同构去重——同根因不暴）；
// 自报行自身写败=静默退（升件不能再升——T-0369 结构性限度在案）。
func (r *Runner) hungerEscalate(ctx context.Context, phase string, cause error) {
	prefix := "hungertick " + phase + " 败"
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		SELECT $1,ops_triage_event('写败','LIFECYCLE-HUNGER',$3),$2,$3,'写败','LIFECYCLE-HUNGER'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
			WHERE event IN ('升件','候票','观测') AND note LIKE $4 AND ts>now()-interval '24 hours')`,
		hungerSeat, hungerTicket, fmt.Sprintf("%s: %v", prefix, cause), prefix+"%"); err != nil {
		log.Printf("[lifecycle] hungertick 自报行落败（结构性限度静默退）: %v（原败: %v）", err, cause)
	}
}
