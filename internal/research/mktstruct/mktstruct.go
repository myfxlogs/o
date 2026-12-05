// Package mktstruct —— 市场结构探针纯检测面（O-60730——业主令2026-12-03③
// 「这么大的异动O没有发现？静默中？」BTC -9.7% 25h 零升件实证根修）。
// canonical=docs/designs/market-structure-probe.md：
//
//	三类事件=range_break(1D收盘破20d高低∧量≥3×中位)/rapid_move(tick窗
//	1h±4%/4h±7%)/vol_spike(1D量≥4×中位∧变动≥3%)；流动性分层<$1M长尾
//	不扫、持仓品种无视分层必扫；fp纹幂等（同棒同桶同档一帧，升档续帧）；
//	读败/陈数据=fail-closed零事件。零交易零 sizing 零仓位回写——纯感知件。
package mktstruct

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	breakWindow  = 20                           // ①破位窗——前 20 确认棒高低界
	breakVolMult = 3.0                          // ①量倍阈（BTC12-02 实棒 4-9×，候选下限全捕）
	rapid1h      = 0.04                         // ②1h 腿阈（主流币极端尾分位）
	rapid4h      = 0.07                         // ②4h 腿阈（BTC12-02 盘中 4h -14%+ 实证）
	volMult      = 4.0                          // ③量倍阈
	volChgPct    = 0.03                         // ③价格变动阈（vs 前棒收盘）
	tierMajorUSD = 10e6                         // A 主流层界
	tierMidUSD   = 1e6                          // B 中层界——<$1M 长尾不扫（毛刺闸）
	minPriorBars = 20                           // klines 事件最少前窗棒数
	barMaxAge    = 36 * time.Hour               // 陈棒不出新事件（禁陈旧 bar 出新鲜事件）
	statsTTL     = time.Hour                    // 统计窗缓存期
	ringKeep     = 4*time.Hour + 10*time.Minute // tick 滑窗深度（4h 腿+余量）
	escCooldown  = 4 * time.Hour                // O-60830 幂等冷却——同 inst 同 kind 升件窗内续帧降观测档
	digestWindow = 30 * time.Minute             // O-69200 非持仓面聚合窗——Check 尾冲刷类级 digest 升件
	digestMax    = 25                           // digest 单窗实例上限（note 体量界+fps 对账串长界）
)

// bar 单棒（确认棒才进窗——形成中帧非事实）。
type bar struct {
	ts     time.Time
	o, c   float64
	h, l   float64
	volCcy float64
}

// tickSample tick 采样点（md_tick_scan.last 每拍落环）。
type tickSample struct {
	ts time.Time
	px float64
}

// instWin 品种窗——确认棒史（新→旧，cap 21）+tick 环。
type instWin struct {
	bars   []bar        // 新→旧 cap breakWindow+1
	ring   []tickSample // 旧→新
	lastTs time.Time    // 已处理棒水印
}

// Detector 市场结构探针（escLoop 60s 拍胞——态在内存，fp 对账兜底重启）。
type Detector struct {
	pool *pgxpool.Pool
	now  func() time.Time
	// tickSrc 行情采样缝（生产=md_tick_scan 全表；桩测注假面）。
	tickSrc func(ctx context.Context) (map[string]float64, error)
	wins    map[string]*instWin
	holds   map[string]bool
	statsAt time.Time
	fired   map[string]bool      // fp 快径册——重启后 DB 对账兜底
	lastEsc map[string]time.Time // O-60830 冷却册——key=inst|kind 上次升件时刻
	// O-69200 件③聚合——非持仓面 market_structure 事件入 digest 缓冲，
	// Check 尾按窗/上限冲刷类级单升（esc_scope='*' 聚合档）；持仓面
	// market_structure_pos 恒逐事件升件不聚合（离钱近火力不降）。
	digest     []digestEntry // 元型/冲刷见 mktstruct_digest.go（棘轮拆分）
	lastDigest time.Time
}

// New 装配（now=time.Now 生产拍）。
func New(pool *pgxpool.Pool) *Detector {
	return &Detector{pool: pool, now: time.Now, tickSrc: nil,
		wins: map[string]*instWin{}, holds: map[string]bool{},
		fired: map[string]bool{}, lastEsc: map[string]time.Time{}}
}

// Check 一拍：持仓面→棒史窗→tick 采样→三类检测。任一读败=fail-closed
// 本拍全让位（禁拿陈旧/缺角数据产假阳性），err 上抛归 escLoop 日志径。
func (d *Detector) Check(ctx context.Context) error {
	if err := d.refreshHolds(ctx); err != nil {
		return fmt.Errorf("holds: %w", err)
	}
	if d.now().Sub(d.statsAt) > statsTTL || d.statsAt.IsZero() {
		if err := d.refreshBars(ctx); err != nil {
			return fmt.Errorf("bars: %w", err)
		}
		d.statsAt = d.now()
	}
	pxs, err := d.tickSource(ctx)
	if err != nil {
		return fmt.Errorf("tick_scan: %w", err)
	}
	// 持仓豁免槽——held 品种无 klines 史（新上市/零窗）tick 环仍须采。
	for inst := range d.holds {
		if d.wins[inst] == nil {
			d.wins[inst] = &instWin{}
		}
	}
	for inst, w := range d.wins {
		cov := d.covered(inst)
		if cov == tierTail {
			continue
		}
		if px, ok := pxs[inst]; ok && px > 0 {
			w.ring = append(w.ring, tickSample{ts: d.now(), px: px})
			cut := d.now().Add(-ringKeep)
			for len(w.ring) > 0 && w.ring[0].ts.Before(cut) {
				w.ring = w.ring[1:]
			}
			d.rapidLeg(ctx, inst, w)
		}
	}
	d.flushDigest(ctx)
	return nil
}

type tier int

const (
	tierTail  tier = iota // 长尾<$1M——不扫（毛刺闸，spec钦定）
	tierMid               // $1M-$10M 中层
	tierMajor             // ≥$10M 主流
)

// covered 覆盖判词——持仓豁免在册即盯（无视分层），余按 USD 中位名义分层。
func (d *Detector) covered(inst string) tier {
	if d.holds[inst] {
		return tierMajor // 持仓豁免——按主流档扫+valence 升档（pos 类）
	}
	usd := d.medUSD(inst)
	switch {
	case usd >= tierMajorUSD:
		return tierMajor
	case usd >= tierMidUSD:
		return tierMid
	default:
		return tierTail
	}
}

// tickSource 行情采样缝实现——生产=md_tick_scan 全表（tickSrc 桩测
// 注假面时本函数不达）。
func (d *Detector) tickSource(ctx context.Context) (map[string]float64, error) {
	if d.tickSrc != nil {
		return d.tickSrc(ctx)
	}
	rows, err := d.pool.Query(ctx, `SELECT inst_id,last::float8 FROM md_tick_scan WHERE last>0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var inst string
		var px float64
		if err := rows.Scan(&inst, &px); err != nil {
			return nil, err
		}
		out[inst] = px
	}
	return out, rows.Err()
}

// medUSD 中位日成交名义（vol_ccy×c——USD 近似分层口径，canonical §3）。
func (d *Detector) medUSD(inst string) float64 {
	w := d.wins[inst]
	if w == nil || len(w.bars) == 0 {
		return 0
	}
	xs := make([]float64, 0, len(w.bars))
	for _, b := range w.bars {
		xs = append(xs, b.volCcy*b.c)
	}
	return median(xs)
}
