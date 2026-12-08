package qtywatch

import (
	"context"
	"fmt"
	"strings"
)

// spotCost 成本本位条目（venue_qty.go spotCost 同构——avg=加权
// 平均成本稳定币面值/单位，covered=腿账推导净持仓量）。
type spotCost struct {
	avg     float64
	covered float64
}

// costReplay 成本引擎（venue_qty.go spotCostBasis 忠实镜像——
// cmd/core 禁 import 故同语义重建：fin_order_leg venue='okx'
// state='filled' 现货腿均价法回放；qty_base 权威→sz_unit 消歧
// （NULL/contract=跳腿禁猜）→px 缺跳腿；SWAP/PERP/# 与非两段式
// inst 结构性排除；稳定币基座/非稳定报价对成本不可稳定单位化
// 排除。判据漂移面=腿谓词——注释锚 venue_qty.go:153-228 同源）。
func (r *Runner) costReplay(ctx context.Context) (map[string]spotCost, error) {
	acc := map[string]*struct{ qty, cost float64 }{}
	rows, err := r.fin.Query(ctx, `SELECT inst_id, side, sz, qty_base, px,
		COALESCE(sz_unit,'')
		FROM fin_order_leg
		WHERE venue='okx' AND state='filled'
		  AND inst_id !~ 'SWAP|PERP|#'
		ORDER BY ts, id`)
	if err != nil {
		return nil, fmt.Errorf("成本腿读败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var instID, side, szUnit string
		var sz float64
		var qtyBase, px *float64
		if err := rows.Scan(&instID, &side, &sz, &qtyBase, &px, &szUnit); err != nil {
			return nil, fmt.Errorf("成本腿扫败: %w", err)
		}
		parts := strings.Split(instID, "-")
		if len(parts) != 2 {
			continue
		}
		base, quote := parts[0], parts[1]
		if stableCcy[base] || !stableCcy[quote] {
			continue
		}
		var bq float64
		switch {
		case qtyBase != nil:
			bq = *qtyBase
		case szUnit == "base":
			bq = sz
		case szUnit == "quote" && px != nil && *px > 0:
			bq = sz / *px
		default:
			continue
		}
		if bq <= 0 || px == nil || *px <= 0 {
			continue
		}
		qa := bq * *px
		a := acc[base]
		if a == nil {
			a = &struct{ qty, cost float64 }{}
			acc[base] = a
		}
		switch side {
		case "buy":
			a.qty += bq
			a.cost += qa
		case "sell":
			if a.qty > 0 {
				a.cost -= a.cost / a.qty * bq
			}
			a.qty -= bq
			if a.qty <= 1e-12 {
				a.qty, a.cost = 0, 0
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("成本腿行读败: %w", err)
	}
	out := make(map[string]spotCost, len(acc))
	for ccy, a := range acc {
		if a.qty > 0 && a.cost > 0 {
			out[ccy] = spotCost{avg: a.cost / a.qty, covered: a.qty}
		}
	}
	return out, nil
}
