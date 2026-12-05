// Package instcensus —— venue 新品普查探针纯感知面（O-60810——venue
// 可交易 instrument 集 × 名册/registry 对拍→新品升件；canonical=
// docs/designs/venue-inst-census.md）：
//
//	名册=fin_strategy(venue=okx)∪fin_position∪fin_bot_order 接触面
//	（fin_opp_eval 机械全覆盖不算「认知在册」——AAPL-USDT-SWAP 1222
//	eval 实证：覆盖≠认知，名册盲在类目不在数据）；
//	资产类=venue instCategory 自判（1=crypto 3=权益/代币化股票
//	4=商品，未识值=潜在新类自动升档）；fp 纹幂等（同 inst 同档一帧，
//	升档续帧）；读败 fail-closed 本拍让位。零交易零 sizing 零仓位
//	回写——纯感知件。
package instcensus

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/escpost"
)

const (
	censusEvery  = 15 * time.Minute // 普查拍距——escLoop 60s 槽内自节流（venue 目录慢变面）
	fireCap      = 40               // 单普查落件上限——首跑名册盲存量分拍排水防插库风暴
	instEvidence = 8                // 每 base 证据 instId 截断（note 体量界）
)

const (
	tierKnown    = 1 // 已知类新品（crypto/commodity）——常规升件档
	tierNewClass = 2 // 新资产类新品（stock_token/cat_*）——升档续帧档
)

// knownClasses 已识资产类集——类外类目（含 venue 未识 instCategory 值）
// 一律按新资产类升档（fail-safe 方向=宁可多唤不可漏新类）。
var knownClasses = map[string]bool{"crypto": true, "commodity": true}

// Detector venue 新品普查探针（escLoop 60s 拍胞内自节流 censusEvery——
// 态在内存 fired 册，reported 档 DB 对账兜底重启）。
type Detector struct {
	pool *pgxpool.Pool
	now  func() time.Time
	// 目录缝（生产=okxws.UniverseCatalog FamSet/Category 同一供给件——
	// 禁第二套 instruments 归一；桩测注假面）。swapFn/spotFn=live USDT
	// 键域 instId 集，catFn=instId→instCategory。
	swapFn func(ctx context.Context) (map[string]bool, error)
	spotFn func(ctx context.Context) (map[string]bool, error)
	catFn  func(ctx context.Context) (map[string]string, error)
	lastAt time.Time
	fired  map[string]bool // fp 快径册——重启后 ops_event 对账兜底
}

// New 装配（now=time.Now 生产拍）。
func New(pool *pgxpool.Pool,
	swapFn, spotFn func(context.Context) (map[string]bool, error),
	catFn func(context.Context) (map[string]string, error)) *Detector {
	return &Detector{pool: pool, now: time.Now, swapFn: swapFn,
		spotFn: spotFn, catFn: catFn, fired: map[string]bool{}}
}

// Check 一拍：节流→目录三拉→名册对拍→reported 档对账→plan→限量落件。
// 任一读败=fail-closed 本拍全让位（禁拿缺角目录产假阳性/假阴性）。
func (d *Detector) Check(ctx context.Context) error {
	now := d.now()
	if !d.lastAt.IsZero() && now.Sub(d.lastAt) < censusEvery {
		return nil
	}
	d.lastAt = now
	sw, err := d.swapFn(ctx)
	if err != nil {
		return fmt.Errorf("swap 目录: %w", err)
	}
	sp, err := d.spotFn(ctx)
	if err != nil {
		return fmt.Errorf("spot 目录: %w", err)
	}
	cats, err := d.catFn(ctx)
	if err != nil {
		return fmt.Errorf("category 目录: %w", err)
	}
	census := buildCensus(sw, sp, cats)
	reg, err := d.registryBases(ctx)
	if err != nil {
		return fmt.Errorf("名册: %w", err)
	}
	reported, err := d.reportedTiers(ctx, candidateScopes(census, reg))
	if err != nil {
		return fmt.Errorf("升档对账: %w", err)
	}
	frames := planFrames(census, reg, reported)
	for i, f := range frames {
		if i >= fireCap {
			break
		}
		d.fire(ctx, f)
	}
	return nil
}

// registryBases 名册接触面→base 集（fin_strategy venue=okx 全态+
// fin_position 未闭+fin_bot_order launched——mktstruct holds 同面先例；
// eval/模板面机械覆盖不入册=名册盲语义本体）。
func (d *Detector) registryBases(ctx context.Context) (map[string]bool, error) {
	rows, err := d.pool.Query(ctx, `SELECT inst_id FROM fin_strategy WHERE venue='okx'
		UNION SELECT inst_id FROM fin_position WHERE state<>'closed'
		UNION SELECT inst_id FROM fin_bot_order WHERE state='launched'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if b := baseOf(id); b != "" {
			out[b] = true
		}
	}
	return out, rows.Err()
}

// reportedTiers 已报档对账——scope(venue:base)→已落最高 tier
// （venue_inst_newclass=2/venue_inst_new=1）。esc_scope 索引面
// （ops_event_scope_id）候选 scope 批量取，重启后内存册空仍幂等。
func (d *Detector) reportedTiers(ctx context.Context, scopes []string) (map[string]int, error) {
	out := map[string]int{}
	if len(scopes) == 0 {
		return out, nil
	}
	rows, err := d.pool.Query(ctx, `SELECT esc_scope,
		max(CASE WHEN esc_class='venue_inst_newclass' THEN 2 ELSE 1 END)
		FROM ops_event
		WHERE esc_class IN ('venue_inst_new','venue_inst_newclass')
		AND esc_scope = ANY($1::text[])
		GROUP BY esc_scope`, scopes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var scope string
		var tier int
		if err := rows.Scan(&scope, &tier); err != nil {
			return nil, err
		}
		out[scope] = tier
	}
	return out, rows.Err()
}

// fire fp 纹幂等升件——快径册→DB 对账→escpost.Insert；新资产类档
// class=venue_inst_newclass（valence 80 研究席直送档）余=venue_inst_new
// （valence 40 事实帧）。读败=不落防刷屏（fp 对账 fail-closed）。
func (d *Detector) fire(ctx context.Context, f frame) {
	fp := fmt.Sprintf("vcen:%s:%s:t%d", f.venue, f.base, f.tier)
	if d.fired[fp] {
		return
	}
	class := "venue_inst_new"
	if f.tier == tierNewClass {
		class = "venue_inst_newclass"
	}
	scope := scopeOf(f.venue, f.base)
	var n int
	if err := d.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_class=$1 AND esc_scope=$2 AND note LIKE '%'||$3||'%'`,
		class, scope, fp).Scan(&n); err != nil || n > 0 {
		return
	}
	note := fmt.Sprintf("vcen %s base=%s class=%s tier=t%d insts=%s fp=%s",
		f.venue, f.base, f.class, f.tier, strings.Join(f.insts, ","), fp)
	if _, err := escpost.Insert(ctx, d.pool, class, scope, note, 0); err == nil {
		d.fired[fp] = true
	}
}
