// tier_btc_cand.go —— O-70630 BTC 臂候选面：md_dcd_product C 向 BTC
// 本位产品快照投影+新鲜度判（与 tier_btc.go 分件=check-lines 棘轮
// >300 硬阻断族——同 tier.go/tier_pick.go/tier_book.go 三分件律）。
package earn

import (
	"context"
	"sort"
)

// tier2BtcCandidates BTC-C 候选集（锚守+本位+结算本位全谓词下推；
// MinSize/MaxSize 由 BTC 额×armSpot 折 USD——pickTier2 纯函数 USD 域
// 复用零改；DistPct=C 向 OTM 距=(strike−spot)/spot）。
func (w *Worker) tier2BtcCandidates(ctx context.Context, c tier2BtcCfg, spot float64) ([]tier2Cand, error) {
	rows, err := w.pool.Query(ctx, `SELECT DISTINCT ON (product_id)
		product_id, uly, strike::float8, spot::float8, annualized_yield::float8,
		min_size::float8, max_size::float8,
		EXTRACT(EPOCH FROM (expiry-now()))/86400.0
		FROM md_dcd_product
		WHERE venue=$1 AND direction='C' AND ts > now()-interval '`+tier2FeedMaxAge+`'
		  AND expiry > now() AND expiry <= now()+make_interval(days => $2)
		  AND annualized_yield >= $3::numeric
		  AND raw->>'notionalCcy'=$4 AND raw->>'quoteCcy'=$5
		  AND strike >= $6::numeric
		ORDER BY product_id, ts DESC`,
		w.venue, c.termDays, c.minAPR, btcLockCcy, w.ccy, c.anchorPx)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tier2Cand
	for rows.Next() {
		var cd tier2Cand
		var strike, pspot, apr, minSz, maxSz, term *float64
		if err := rows.Scan(&cd.ProductID, &cd.Uly, &strike, &pspot, &apr, &minSz, &maxSz, &term); err != nil {
			return nil, err
		}
		if strike == nil || pspot == nil || apr == nil || term == nil || *term <= 0 || *pspot <= 0 {
			continue // 字段缺位=不可评估跳过（fail-closed 不臆造）
		}
		cd.Strike, cd.Spot, cd.APR, cd.TermDays = *strike, *pspot, *apr, *term
		// C 向 OTM 安全边际=(strike−spot)/spot——锚守下天然深 OTM
		// （strike≥82k vs spot~47k），minDist 为一致性兜底闸。
		cd.DistPct = (cd.Strike - cd.Spot) / cd.Spot
		// 规模带 BTC 额→USD 折算（armSpot 统一价——headroom/clip 同
		// USD 域可比；min_size=0.0001 BTC≈$5 级下限）。
		if minSz != nil {
			cd.MinSize = *minSz * spot
		}
		if maxSz != nil {
			cd.MaxSize = *maxSz * spot
		}
		out = append(out, cd)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].APR > out[j].APR })
	return out, nil
}

// tier2BtcFeedStale BTC-C 产品快照新鲜度判（direction='C'∧
// notionalCcy='BTC' 域——P 向鲜行不掩蔽 C 向断供同 O-70570 律）。
func (w *Worker) tier2BtcFeedStale(ctx context.Context) bool {
	var ageH float64
	if err := w.pool.QueryRow(ctx, `SELECT COALESCE(EXTRACT(EPOCH FROM (now()-max(ts)))/3600.0, 1e9)
		FROM md_dcd_product WHERE venue=$1 AND direction='C'
		  AND raw->>'notionalCcy'=$2`, w.venue, btcLockCcy).Scan(&ageH); err != nil {
		return false
	}
	return ageH > 72
}
