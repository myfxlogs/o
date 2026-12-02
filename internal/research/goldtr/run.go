// Package goldtr —— GOLD# Donchian 60/20 趋势族评估臂（工单O-54600
// O-54599 普查 rank1 交付件③——md_klines venue='xmglobal' 1D 确认棒→
// 双通道突破/收破态机→fin_opp_eval（gold_donchian;long_perp/short_perp）
// →fin_proposal（dedupe 同 dirtrend persist）。paper-only 族——真单径
// 未建（execfam.PaperOnly 册载，excell Drillable=false 拦 probe→live）。
//
// 信号语义（spec 钦定 Donchian60/20，非 dirtrend 动量延续形）：
// 入场=收破前 60 棒通道（entry_lookback）；在题=收未破反向 20 棒
// 通道（exit_lookback——结构出场无止损硬线）；态机=自末棒回扫，
// 先遇 60 破=在题（age=距破棒数），先遇 20 破=题殁。verdict=
// proposed 持续整个信号期——准入龄闸归 lifecycle onset 律
// （evidence.signal_age_bars/signal_age_known 同 dirmom 键域），
// 题殁日 rejected=dirpaper dir_signal_flip 结构出场触发件。
//
// winrate-CI：回放窗全程模拟 60/20 往返——入场即开仓、20 破即结，
// obs=逐笔 log 收益（多正号空负号同构合并），hold=持仓天数；
// e_d=mean(obs)/mean(hold)，net_apr=(e_d−friction_rt/hold_days)·365。
//
// verdict=proposed ⟺ 在题 ∧ N≥min_signal_samples ∧ LB≥winrate_lb ∧
// net_apr≥min_net_apr ∧ sigma_d>0 ∧ 末棒≤stale_h；reject 真因=
// no_thesis|thin_samples|lb_weak|net_thin|sigma_zero；proposed 时反
// 方向行落 rejected+counter_signal（同 dirtrend 翻面证伪）；题殁
// 双向各落 rejected 如实记（双向信念同殁=flip 出场触发）。
package goldtr

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
	"o/internal/platform/roster"
	"o/internal/platform/writefail"
	"o/internal/research/armwatch"
)

const (
	Template = "gold_donchian" // execfam 册键同源
	bar      = "1D"
)

var paramKeys = []string{
	"research.goldtr.scan_interval_min", "research.goldtr.entry_lookback",
	"research.goldtr.exit_lookback", "research.goldtr.replay_days",
	"research.goldtr.winrate_lb", "research.goldtr.min_signal_samples",
	"research.goldtr.hold_days", "research.goldtr.friction_rt",
	"research.goldtr.min_net_apr", "research.goldtr.symbols",
}

type Params struct {
	ScanIv     time.Duration
	EntryLB    int
	ExitLB     int
	Replay     int
	WinrateLB  float64
	MinSamples int
	HoldDays   float64
	FrictionRT float64
	MinNetAPR  float64
	Symbols    []string
}

// Runner 金趋势评估岗（md 池——fin_opp_eval/fin_proposal/fin_opp_template
// 正本+fin_strategy 只读副本+md_klines 桥面，研究域同池惯例）。venue=
// 构造参（分 venue 族律——CFD 户域归 fin_venue_roster 名册非码内字面量，
// 同 NewRunnerVenue 先例）。
type Runner struct {
	pool  *pgxpool.Pool
	cfg   *config.Client
	venue string
	seat  string
	rej   *rejects.Door
	watch *armwatch.Watch
}

// NewRunnerVenue venue 参数化构造（dcd.go 装配面传 CFD 户域——字面量
// 唯一位在 cmd/ 装配层，臂内零 venue 字面量）。
func NewRunnerVenue(pool *pgxpool.Pool, cfg *config.Client, venue, seat string) *Runner {
	return &Runner{pool: pool, cfg: cfg, venue: venue, seat: seat,
		watch: armwatch.New(seat),
		rej: rejects.New("research", "goldtr_missing_params", "goldtr_stale_bars",
			"goldtr_thin_bars", "goldtr_write_err", "gate_kill")}
}

// AttachAlerter 挂业主告警通道（臂静默——T-0117 返修同径）。
func (r *Runner) AttachAlerter(a *notify.Alerter) *Runner { r.watch.AttachAlerter(a); return r }

// ScanOnce 单拍壳（工具/实证件消费——scan 本体私有语义不变）。
func (r *Runner) ScanOnce(ctx context.Context) error { return r.scan(ctx) }

// Run 在岗（注册+心跳+ticker 拍——klines 无事件脊，日棒粒度 ticker 正解；
// sched-exempt-ok：慢特征评估节拍非轮询拉取）。
func (r *Runner) Run(ctx context.Context, errc chan<- error) {
	if err := roster.Register(ctx, r.pool, r.seat, "research",
		"md_klines 1D(CFD 户域构造参)→Donchian60/20 态机+winrate-CI→趋势评估卡+提案（paper-only 族）", nil); err != nil {
		errc <- fmt.Errorf("%s register: %w", r.seat, err)
		return
	}
	go roster.BeatLoop(ctx, r.pool, r.seat, 30*time.Second, errc)
	iv := 4 * time.Hour // 判据未读前兜底节距（拍内 params 重读热启）
	for {
		if err := r.scan(ctx); err != nil {
			log.Printf("[research/goldtr] 拍败: %v", err)
			writefail.Report(ctx, "research/goldtr", "工单O-54600", "RESEARCH-TICK/goldtr", "拍败: "+err.Error())
		}
		if p, err := r.params(); err == nil && p.ScanIv > 0 {
			iv = p.ScanIv
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(iv): // sched-exempt-ok：评估节拍非轮询拉取
		}
	}
}

// staleBars 末确认棒陈界（research.goldtr.stale_h 懒读缺省 56h——
// dirtrend 同钦定值：CFD 周末休市日棒缺勤=常态非断供，陈界放行周空）。
func (r *Runner) staleBars() time.Duration {
	if v, err := r.cfg.GetFloat("research.goldtr.stale_h"); err == nil && v > 0 {
		return time.Duration(v * float64(time.Hour))
	}
	return 56 * time.Hour
}

// params 判据全 app_config 机读（缺/坏=fail-closed 不评估不虚构判据）。
func (r *Runner) params() (Params, error) {
	var p Params
	get := func(k string) (float64, error) { return r.cfg.GetFloat(k) }
	var err error
	var iv float64
	if iv, err = get(paramKeys[0]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[0], err)
	}
	p.ScanIv = time.Duration(iv) * time.Minute
	var el, xl, rp, ms float64
	if el, err = get(paramKeys[1]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[1], err)
	}
	p.EntryLB = int(el)
	if xl, err = get(paramKeys[2]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[2], err)
	}
	p.ExitLB = int(xl)
	if rp, err = get(paramKeys[3]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[3], err)
	}
	p.Replay = int(rp)
	if p.WinrateLB, err = get(paramKeys[4]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[4], err)
	}
	if ms, err = get(paramKeys[5]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[5], err)
	}
	p.MinSamples = int(ms)
	if p.HoldDays, err = get(paramKeys[6]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[6], err)
	}
	if p.FrictionRT, err = get(paramKeys[7]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[7], err)
	}
	if p.MinNetAPR, err = get(paramKeys[8]); err != nil {
		return p, fmt.Errorf("%s: %w", paramKeys[8], err)
	}
	if p.Symbols = r.cfg.GetStringList(paramKeys[9]); len(p.Symbols) == 0 {
		return p, fmt.Errorf("%s 缺/空=宇宙零（fail-closed 不虚构标的）", paramKeys[9])
	}
	if p.EntryLB < 2 || p.ExitLB < 2 || p.ExitLB >= p.EntryLB ||
		p.Replay < 1 || p.MinSamples < 1 {
		return p, fmt.Errorf("判据下界违例 entry=%d exit=%d replay=%d min_samples=%d（出<入通道+窗结构下界）",
			p.EntryLB, p.ExitLB, p.Replay, p.MinSamples)
	}
	return p, nil
}

// scan 一拍：宇宙逐 inst 取 entry+replay+1 确认棒→态机+判词→写批事务落卡。
func (r *Runner) scan(ctx context.Context) error {
	to := 2 * time.Minute
	if v, err := r.cfg.GetFloat("funding.scan_timeout_s"); err == nil && v > 0 {
		to = time.Duration(v) * time.Second // 期界包络同键复用（dirtrend 同径）
	}
	sctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	ctx = sctx
	if k, err := r.cfg.GetBool("gate.kill.goldtr"); err == nil && k {
		r.rej.Inc("gate_kill")
		return nil
	}
	r.watch.SetBeat(24 * time.Hour)
	r.watch.Check(ctx)
	p, err := r.params()
	if err != nil {
		r.rej.Inc("goldtr_missing_params")
		return fmt.Errorf("判据缺位=不评估（fail-closed）: %w", err)
	}
	need := p.EntryLB + p.Replay + 1
	var cards []card
	for _, inst := range p.Symbols {
		cl, ts, n, err := r.closes(ctx, inst, need)
		if err != nil {
			return err
		}
		if n < need {
			r.rej.Inc("goldtr_thin_bars")
			continue
		}
		if time.Since(ts) > r.staleBars() {
			r.rej.Inc("goldtr_stale_bars")
			continue // 陈棒面不评估（快照禁令同 funding 新鲜度语义）
		}
		cards = append(cards, evalCard(inst, cl, ts, p))
	}
	if err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		for _, c := range cards {
			if c.sig == "no_thesis" {
				for _, d := range []string{"long_perp", "short_perp"} {
					if err := r.writeEval(ctx, tx, c.inst, d, "rejected", "no_thesis", c, p); err != nil {
						r.rej.Inc("goldtr_write_err")
						return err
					}
				}
				continue
			}
			if err := r.writeEval(ctx, tx, c.inst, c.sig, c.verdict, c.reason, c, p); err != nil {
				r.rej.Inc("goldtr_write_err")
				return err
			}
			if c.verdict == "proposed" {
				if err := r.writeEval(ctx, tx, c.inst, c.opp, "rejected", "counter_signal", c, p); err != nil {
					r.rej.Inc("goldtr_write_err")
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	// O-38640 产出语义：判词卡>0=实质产出 OK；宇宙空=合理零产出 Quiet。
	if len(cards) > 0 {
		r.watch.OK()
	} else if len(p.Symbols) == 0 {
		r.watch.Quiet()
	}
	return nil
}
