// Package instcensus —— venue 新品普查探针纯感知面（O-60810——venue
// 可交易 instrument 集 × 名册/registry 对拍→新品升件；canonical=
// docs/designs/venue-inst-census.md）：
//
//	名册=fin_strategy(venue=okx)∪fin_position∪fin_bot_order 接触面
//	（fin_opp_eval 机械全覆盖不算「认知在册」——AAPL-USDT-SWAP 1222
//	eval 实证：覆盖≠认知，名册盲在类目不在数据）；
//	资产类=venue instCategory 自判（1=crypto 3=权益/代币化股票
//	4=商品，未识值=潜在新类自动升档）；O-69200 digest 化——同拍同档
//	帧合一类级升件（bases=/detail= 实例清单，reportedTiers 双轨幂等，
//	升档续帧语义不变）；读败 fail-closed 本拍让位。零交易零 sizing
//	零仓位回写——纯感知件。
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
// 态在内存零缓存：O-69200 digest 化后幂等全归 reportedTiers DB 对账，
// 重启天然幂等无需内存册）。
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
}

// New 装配（now=time.Now 生产拍）。
func New(pool *pgxpool.Pool,
	swapFn, spotFn func(context.Context) (map[string]bool, error),
	catFn func(context.Context) (map[string]string, error)) *Detector {
	return &Detector{pool: pool, now: time.Now, swapFn: swapFn,
		spotFn: spotFn, catFn: catFn}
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
	if len(frames) > fireCap {
		frames = frames[:fireCap]
	}
	// O-69200 件③聚合落件——同档帧合一 digest 升件（类级单升+实例清单），
	// 替逐 base 升件：pending 队列 280帧/7d→拍级 digest；reportedTiers
	// 双轨解析（per-base fp 串 + digest bases= 串）幂等语义不变。
	for tier := tierNewClass; tier >= tierKnown; tier-- {
		var group []frame
		for _, f := range frames {
			if f.tier == tier {
				group = append(group, f)
			}
		}
		if len(group) > 0 {
			d.fireDigest(ctx, tier, group)
		}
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
// （venue_inst_newclass=2/venue_inst_new=1）。双轨：①per-base 行
// esc_scope 索引面（ops_event_scope_id）批量取；②O-69200 digest 行
// note bases= 串逐 base 补档（升件+观测同收）。重启后内存零态仍幂等。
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// O-69200 digest 双轨——聚合升件/观测行 esc_scope='*' 不入上支，
	// bases= 串逐 base 补档（tier 由 esc_class 定：newclass=2/余=1，
	// 只升不降取 max 同 planFrames 语义）。升件+观测两事件同收——
	// 经济闸降级的 digest 观测行同样算已报（信息已落账不重报）。
	drows, err := d.pool.Query(ctx, `SELECT esc_class, note FROM ops_event
		WHERE esc_class IN ('venue_inst_new','venue_inst_newclass')
		AND note LIKE 'vcen-digest%'`)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	for drows.Next() {
		var class, note string
		if err := drows.Scan(&class, &note); err != nil {
			return nil, err
		}
		tier := 1
		if class == "venue_inst_newclass" {
			tier = 2
		}
		for _, b := range digestBases(note) {
			sc := scopeOf("okx", b)
			if out[sc] < tier {
				out[sc] = tier
			}
		}
	}
	return out, drows.Err()
}

// digestBases vcen-digest note 的 bases= CSV 抽取（bases= token 至
// 首个空白止——base 词表无空白/逗号内嵌，detail= 段不参与）。
func digestBases(note string) []string {
	i := strings.Index(note, "bases=")
	if i < 0 {
		return nil
	}
	rest := note[i+6:]
	if j := strings.IndexByte(rest, ' '); j >= 0 {
		rest = rest[:j]
	}
	return strings.Split(rest, ",")
}

// fireDigest O-69200 件③聚合落件——同拍同档帧合一 digest 升件：
// class 级单升（esc_scope='*' 聚合档约定）+bases=/detail= 实例清单；
// per-base fp 幂等由 reportedTiers digest 双轨承担（bases= 串逐 base
// 补档），本径不再逐 base 查 fp。经济闸降级的 digest 落「观测」行同样
// 计已报（reportedTiers 双事件同收）。读败=不落防刷屏（err 上抛归
// Check fail-closed 本拍让位——下拍重排重试）。
func (d *Detector) fireDigest(ctx context.Context, tier int, frames []frame) {
	class := "venue_inst_new"
	if tier == tierNewClass {
		class = "venue_inst_newclass"
	}
	bases := make([]string, 0, len(frames))
	details := make([]string, 0, len(frames))
	fps := make([]string, 0, len(frames))
	for _, f := range frames {
		bases = append(bases, f.base)
		details = append(details, fmt.Sprintf("%s:%s:%s", f.base, f.class, strings.Join(f.insts, "+")))
		fps = append(fps, fmt.Sprintf("vcen:%s:%s:t%d", f.venue, f.base, f.tier))
	}
	fp := fmt.Sprintf("vcend:%s:t%d:n%d", d.now().UTC().Format("20060102T1504"), tier, len(frames))
	note := fmt.Sprintf("vcen-digest venue=okx tier=t%d n=%d bases=%s detail=%s fps=%s fp=%s",
		tier, len(frames), strings.Join(bases, ","),
		strings.Join(details, "|"), strings.Join(fps, ";"), fp)
	_, _ = escpost.Insert(ctx, d.pool, class, "*", note, 0)
}
