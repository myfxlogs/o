// tier_pick.go —— O-70470 tier2 候选产品面：md_dcd_product 快照投影+
// 纯函数挑选（APR 降序首个可行——uly 不叠∧dist 安全边际∧规模带∧clip
// 截量）。与 tier.go 分件=check-lines 棘轮（>300 硬阻断族）。
package earn

import (
	"context"
	"math"
	"sort"
)

// tier2Cand 候选产品行（md_dcd_product 最新快照投影）。
type tier2Cand struct {
	ProductID   string
	Uly         string
	Strike      float64
	Spot        float64
	APR         float64
	MinSize     float64
	MaxSize     float64
	TermDays    float64
	DistPct     float64
	NotionalUSD float64 // pick 后回填
}

// tier2Candidates P 向 USDT 锁仓产品候选（锁仓≤30d∧apr≥阈——DISTINCT ON
// product_id 取最新快照；锁币/现价缺位行 Go 侧滤除不臆造）。
func (w *Worker) tier2Candidates(ctx context.Context, minAPR float64) ([]tier2Cand, error) {
	rows, err := w.pool.Query(ctx, `SELECT DISTINCT ON (product_id)
		product_id, uly, strike::float8, spot::float8, annualized_yield::float8,
		min_size::float8, max_size::float8,
		EXTRACT(EPOCH FROM (expiry-now()))/86400.0,
		COALESCE(raw->>'notionalCcy','')
		FROM md_dcd_product
		WHERE venue=$1 AND direction=$2 AND ts > now()-interval '`+tier2FeedMaxAge+`'
		  AND expiry > now() AND expiry <= now()+interval '`+tier2TermMax+`'
		  AND annualized_yield >= $3::numeric
		ORDER BY product_id, ts DESC`, w.venue, tier2Dir, minAPR)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tier2Cand
	for rows.Next() {
		var c tier2Cand
		var lockCcy string
		var strike, spot, apr, minSz, maxSz *float64
		var term *float64
		if err := rows.Scan(&c.ProductID, &c.Uly, &strike, &spot, &apr, &minSz, &maxSz, &term, &lockCcy); err != nil {
			return nil, err
		}
		if lockCcy != w.ccy || strike == nil || spot == nil || apr == nil || term == nil || *term <= 0 {
			continue // 锁币非本位/字段缺位=不可评估跳过（fail-closed 不臆造）
		}
		c.Strike, c.Spot, c.APR, c.TermDays = *strike, *spot, *apr, *term
		if minSz != nil {
			c.MinSize = *minSz
		}
		if maxSz != nil {
			c.MaxSize = *maxSz
		}
		if c.Spot > 0 && c.Strike > 0 {
			c.DistPct = (c.Spot - c.Strike) / c.Spot
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// APR 降序——pickTier2 取首个可行者=最优 yield 优先（DISTINCT ON
	// 语义锁 product_id,ts DESC 序，收益序 Go 侧补）。
	sort.Slice(out, func(i, j int) bool { return out[i].APR > out[j].APR })
	return out, nil
}

// tier2StrategyRef 伞策略行 id 解析（fin_0357 种子 template_ref='earn_tier2'；
// 缺席=false→tier2_config_missing fail-closed——闸要 StrategyRef!=0 且
// 敞口统计 JOIN fin_strategy，哨兵/幻影 ref=恒拒或隐身双伤已驳回实证）。
func (w *Worker) tier2StrategyRef(ctx context.Context) (int64, bool) {
	var id int64
	if err := w.pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref=$1 ORDER BY id LIMIT 1`,
		tier2StrategyTemplate).Scan(&id); err != nil {
		return 0, false
	}
	return id, true
}

// tier2FeedStale 产品快照新鲜度判（让位原因分流原料——陈 feed 与
// 真无货分键：前者=桥投影断供须修数据面，后者=市道无货正常让位）。
// O-70570：鲜度域收窄 direction='P'——全方向 max(ts) 会被 C 向鲜行
// 掩蔽 P 向断供（qDcd 谓词缺臂实证：C 流 P 冻 38 天报「no_product」
// 非「stale_feed」——断供信号结构性失明）。读败=false 按不陈处理
// （fail-open 于观测面——候选闸本身已 fail-closed）。
func (w *Worker) tier2FeedStale(ctx context.Context) bool {
	var ageH float64
	if err := w.pool.QueryRow(ctx, `SELECT COALESCE(EXTRACT(EPOCH FROM (now()-max(ts)))/3600.0, 1e9)
		FROM md_dcd_product WHERE venue=$1 AND direction=$2`, w.venue, tier2Dir).Scan(&ageH); err != nil {
		return false
	}
	return ageH > 72
}

// pickTier2 纯函数——候选挑选（桩测面）：APR 降序输入，逐个过
// dist 安全边际∧uly 不叠∧规模带∧clip 截量，返首个可行者。
func pickTier2(cands []tier2Cand, busyUly map[string]bool, minDist, headroom, clip float64) (tier2Cand, bool) {
	for _, c := range cands {
		if busyUly[c.Uly] || c.DistPct < minDist {
			continue
		}
		n := math.Min(math.Min(headroom, clip), c.MaxSize)
		if c.MaxSize <= 0 {
			n = math.Min(headroom, clip)
		}
		if n < c.MinSize || n <= 0 {
			continue
		}
		c.NotionalUSD = n
		return c, true
	}
	return tier2Cand{}, false
}
