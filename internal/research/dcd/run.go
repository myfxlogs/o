// run.go —— dcd 臂 Runner（T-0102）：注册表读枚举面→feed 扫产品→快照落
// md_dcd_product→评估闸→fin_opp_eval/fin_proposal 同链。触发=慢周期拍
// （research.dcd.scan_interval_min 热启）——产品在架面无推送事件（REST 保留面，
// okx-asset-funding 档界桩）。枚举面=探员岗第二面（岗心跳由 funding Runner
// 持有——同岗多面不重复注册）。
package dcd

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/events"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
	"o/internal/research/armwatch"
)

// Coins 逐币可动余量读件（notional 闸判据源——cmd 装配注入；nil/缺币=闸缺位
// unevaluable fail-closed 禁虚构判据）。
type Coins func(ctx context.Context) (map[string]float64, error)

// Runner dcd 枚举臂（feed 缺席=枚举让位 WARN——凭据落位重启即上岗）。
type Runner struct {
	pool   *pgxpool.Pool
	cfg    *config.Client
	rej    *rejects.Door
	feed   Feed
	coins  Coins
	fin    *pgxpool.Pool // T-0353 件③④：SG fin 正本池（条件请求+升件行写径）
	alert  *notify.Alerter
	lastAt time.Time // 最小间隔节流（T-0102 修补7——ev_account 每 ~5s 触发曾
	// 致产品面 429 风暴；research.dcd.scan_interval_min 热启，缺=30min 底）。
	watch         *armwatch.Watch // 臂活性看门（T-0117 返修——四臂共用件非 dcd 独份）
	failStreak    int             // T-0353 件③：连败计数（成功扫描拍清零）
	timeoutStreak int             // 工单#45761：期界超时连击计数（拍距指数退避档——不入 failStreak 判死账）
	lastOK        time.Time       // 节流空拍不冒充成功；只用真实完成的扫描拍清连败
	retired       bool            // 条件请求盒持久闸命中（待业主明确 fulfilled 才复扫）
}

func NewRunner(pool *pgxpool.Pool, cfg *config.Client) *Runner {
	return &Runner{pool: pool, cfg: cfg, watch: armwatch.New("dcd 枚举"),
		rej: rejects.New("research", "dcd_missing_params", "dcd_feed_failed",
			"dcd_registry_read_failed", "dcd_write_err", "dcd_coins_absent", "dcd_skip_scope_ccy", "dcd_feed_empty", "dcd_scan_timeout",
			"owner_domain_gap", "gap_write_err", "gap_writer_missing", "dcd_fail_streak_retire",
			"dcd_retire_state_read_err", "dcd_retire_writer_missing")}
}

// AttachFeed 挂枚举读件（cmd 装配层 REST 签名闭包）。
func (r *Runner) AttachFeed(fn Feed) *Runner { r.feed = fn; return r }

// AttachCoins 挂逐币可动余量读件（notional 闸判据源）。
func (r *Runner) AttachCoins(fn Coins) *Runner { r.coins = fn; return r }

// AttachFin 挂 fin 正本池（SG——fin_condition_gap/ops_event 写径；
// nil=分流与升件写径缺，fail-closed 显形不静默）。
func (r *Runner) AttachFin(pool *pgxpool.Pool) *Runner { r.fin = pool; return r }

// AttachAlerter 挂业主告警通道（臂静默——T-0117 返修：走 Alert() 非 log 前缀；
// T-0353 件③自停告警同径留 ref）。
func (r *Runner) AttachAlerter(a *notify.Alerter) *Runner {
	r.alert = a
	r.watch.AttachAlerter(a)
	return r
}

// Run 枚举臂在岗（funding 同构事件化——T-0048 周期环拆：ev_account/ev_funding
// 帧驱动评估一拍；产品在架面无推送事件，账户/结算帧=节拍源，D-0008-B 轮询禁；
// T-0353 件③连败机判经 scanTracked 壳）。
func (r *Runner) Run(ctx context.Context, errc chan<- error) {
	events.ListenLoop(ctx, r.pool, "research-dcd", []string{"ev_account", "ev_funding"}, r.scanTracked)
}

// surfaces 枚举面读表（注册表×模板适用声明 join——「注册+声明=探员即枚举」
// 扩张机制唯一真源；关态面随全集返出——扩张自证断言面，scan 只取 enabled）。
// O-33377：声明闸不挂 t.enabled——产品册=venue 真相目录非策略产出，模板
// 禁用不该弄瞎传感器（287249 案禁因复核恰需新鲜目录证伪；提案闸在下游
// 模板合格判据另闸，目录新鲜≠放行）。面级 kill-switch=cs.enabled 照旧。
func (r *Runner) surfaces(ctx context.Context) ([]Surface, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT cs.venue,cs.surface,cs.endpoint_family,
		cs.product_family,cs.enabled
		FROM fin_capability_surface cs
		JOIN fin_opp_template t ON t.venue=cs.venue AND t.surface=cs.surface
		WHERE cs.rw_class='read' AND t.template IN ('dcd_call','dcd_put')
		ORDER BY 1,2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Surface
	for rows.Next() {
		var s Surface
		if err := rows.Scan(&s.Venue, &s.Surface, &s.EndpointFamily, &s.ProductFamily, &s.Enabled); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// scan 一拍：判据→枚举面→逐面扫产品→快照+评估+闸。
func (r *Runner) scan(ctx context.Context) error {
	iv := 30 * time.Minute
	if v, err := r.cfg.GetFloat("research.dcd.scan_interval_min"); err == nil && v > 0 {
		iv = time.Duration(v) * time.Minute
	}
	// 工单#45761：期界超时连击=端点慢非臂死——拍距指数退避减突发压
	// （iv×2^timeoutStreak，封顶 ×8=默认 30min→4h；成功/真败拍清零）。
	if r.timeoutStreak > 0 {
		shift := r.timeoutStreak
		if shift > 3 {
			shift = 3
		}
		iv *= 1 << shift
	}
	if time.Since(r.lastAt) < iv {
		return nil // 节流窗内让位（事件风暴≠扫描风暴）
	}
	r.lastAt = time.Now()
	r.watch.SetBeat(iv)
	r.watch.Check(ctx) // T-0117 臂静默判定（业主通道 Alert 一次抑刷屏）
	sctx, cancel := armwatch.DeadlineCtx(ctx, r.cfg, "research.dcd.scan_timeout_s", 8*time.Minute)
	defer cancel()
	ctx = sctx // T-0244 期界包络（挂死径封——N对×调用+退避无总deadline 收口）
	p, err := r.params()
	if err != nil {
		r.rej.Inc("dcd_missing_params")
		return fmt.Errorf("判据缺位=不可评估（fail-closed）: %w", err)
	}
	ss, err := r.surfaces(ctx)
	if err != nil {
		r.rej.Inc("dcd_registry_read_failed")
		return fmt.Errorf("注册表读败: %w", err)
	}
	if r.feed == nil {
		log.Printf("WARN [research/dcd] 枚举读件缺席（凭据落位后重启即上岗）")
		return nil
	}
	for _, s := range ss {
		if !s.Enabled {
			continue // 关态面不真探（扩张自证只到「注册即被枚举」可见层）
		}
		ps, err := r.feed(ctx, s)
		if err != nil {
			if ctx.Err() == context.DeadlineExceeded { // 期界触达显形（驳回修①——超时专用计数非通用败；工单#45761 超时分型上抛判死账外）
				r.rej.Inc("dcd_scan_timeout")
				return scanTimeoutError{surface: s.Surface, err: err}
			}
			r.rej.Inc("dcd_feed_failed")
			return fmt.Errorf("面 %s 读败 fail-closed（不造零快照）: %w", s.Surface, err)
		}
		if err := r.scanSurface(ctx, s, ps, p); err != nil {
			return err
		}
	}
	if len(ss) > 0 {
		r.watch.OK() // 成功产出拍（恢复清标——再静默可再报）
	}
	r.lastOK = time.Now()
	return nil
}

// scanTimeoutError 期界包络超时分型（工单#45761——scanTracked 凭此把
// 「端点慢」与「臂真败」分账：超时不入 failStreak 判死账，拍距走
// timeoutStreak 指数退避；真 venue 败/读败照旧连败计）。
type scanTimeoutError struct {
	surface string
	err     error
}

func (e scanTimeoutError) Error() string {
	return fmt.Sprintf("面 %s 期界超时（端点慢非臂死）: %v", e.surface, e.err)
}
func (e scanTimeoutError) Unwrap() error { return e.err }

// scanSurface 单面：快照留痕+评估落卡+阈闸提案。
func (r *Runner) scanSurface(ctx context.Context, s Surface, ps []Product, p Params) error {
	// O-33377：目录解钳≠放行——模板启用集面级取一次，禁用模板评估卡照落
	// （复核拍证据面）但 persistEval 闸不起提案行（钱径闸在模板态）。
	tplOn, err := r.enabledTemplates(ctx, s)
	if err != nil {
		r.rej.Inc("dcd_write_err")
		return err
	}
	skipCcy := 0 // T-0117 修4：USDT 计价硬闸（业主令 10-25——非 USDT 产品
	// 枚举期挡不入 eval：异币评出 insufficient_balance=误导性条件缺口；产品
	// 行照留宇宙可见性保留）。
	var items []scanItem // O-49274：USDT 计价集收集——yield 段复用 spot/avail 零重取
	for _, prod := range ps {
		spot := r.spot(ctx, prod.Uly)
		if prod.QuoteCcy != "" && prod.QuoteCcy != "USDT" {
			skipCcy++
			if err := r.persistProduct(ctx, s, prod, spot); err != nil {
				r.rej.Inc("dcd_write_err")
				return err
			}
			continue // 行留痕不评估
		}
		avail, ok := r.availOf(ctx, prod)
		e := Evaluate(prod, spot, avail, p)
		if !ok {
			e.Verdict, e.Reason = "unevaluable", "coins_absent"
		}
		if err := r.persistProduct(ctx, s, prod, spot); err != nil {
			r.rej.Inc("dcd_write_err")
			return err
		}
		dup, err := r.directionStacked(ctx, prod.Uly, e.Template)
		if err != nil {
			r.rej.Inc("dcd_write_err")
			return err
		}
		if dup && e.Verdict == "proposed" {
			e.Verdict, e.Reason = "rejected", "duplicate_direction"
		}
		if err := r.persistEval(ctx, e, tplOn); err != nil {
			r.rej.Inc("dcd_write_err")
			return err
		}
		items = append(items, scanItem{prod: prod, spot: spot, av: avail, ok: ok})
	}
	// O-49274 选品臂：双条件放行律评估+报价排序面（USDT 计价集——
	// 非 USDT 枚举期挡同主径；判词钦定不议只造机械面）。
	if err := r.yieldPass(ctx, s, items, p, tplOn); err != nil {
		r.rej.Inc("dcd_write_err")
		return err
	}
	if skipCcy > 0 {
		r.rej.Inc("dcd_skip_scope_ccy") // T-0243 层①：skip 集黑盒修——计数可见非仅日志
		log.Printf("[research/dcd] 面 %s skipped_scope_ccy=%d（非 USDT 计价产品枚举期挡——范围硬闸）", s.Surface, skipCcy)
	}
	if len(ps) == 0 { // T-0243 层②：feed 空集显形（如实报空非静默零帧——真空/解析落两可皆须可见）
		r.rej.Inc("dcd_feed_empty")
		log.Printf("WARN [research/dcd] 面 %s feed 空集（products=0——OKX 面真空或上游断供，如实呈）", s.Surface)
	}
	return nil
}

// enabledTemplates 面级模板启用集（venue×surface×template 三键——禁用
// 模板评估照跑、提案闸在 persistEval；读败上抛 fail-closed）。
func (r *Runner) enabledTemplates(ctx context.Context, s Surface) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT template FROM fin_opp_template
		WHERE venue=$1 AND surface=$2 AND enabled`, s.Venue, s.Surface)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out[t] = true
	}
	return out, rows.Err()
}

// params 判据全 config 热启读（任一缺=fail-closed 不可评估）。
func (r *Runner) params() (Params, error) {
	var p Params
	for _, kv := range []struct {
		k string
		v *float64
	}{
		{"research.dcd.min_dist_pct", &p.MinDistPct},
		{"research.dcd.max_term_days", &p.MaxTermDays},
		{"research.dcd.min_apr", &p.MinAPR},
		{"research.dcd.notional_pct", &p.NotionalPct},
	} {
		v, err := r.cfg.GetFloat(kv.k)
		if err != nil {
			return p, fmt.Errorf("%s: %w", kv.k, err)
		}
		*kv.v = v
	}
	return p, nil
}

// ScanOnce 单拍壳（工具/实证件消费）。
func (r *Runner) ScanOnce(ctx context.Context) error { return r.scan(ctx) }

func nullF(f float64) any {
	if f == 0 {
		return nil
	}
	return f
}

func nullT(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
