package main

// venue_qty.go —— O-70660 币量本位 NAV 判据读面（业主令 2026-12-08：
// NAV=每币按数量计不做 USD 折算入判决，USD 折算仅留展示面——BTC±5%
// 价噪对判决结构性出局；量变=真损真赚照常入判）。
//
// NAV 消费方对账（本票判据面迁移范围）：
//   - guard dd 硬线（AttachEquity）→ 本读面稳定币量合计（判决序列
//     src='guard_dd_qty'——USD 折算旧序列 guard_dd_bar 退役判读面）；
//   - riskGate 集中度闸 okx 支（check.go/dir_gate.go equity 分母）→
//     本读面同值（名义仓位 USD÷稳定币量≈USD 本位——USDT 本位簿
//     数值连续，价噪免疫为增益面）；
//   - md_equity_curve ccy='NAV' USD 聚合读面（annualized 回退/shapegate
//     本金线/riskcap/ops 面）→ 暂保 USD 聚合——nav_gate.go:40 钦定
//     「USD 聚合读面续供——按币簿记行另载」，按币数量行本已供判据
//     原料（业主令 2026-11-09），标量判据消费方逐件迁移列对账后续；
//   - mt5 CFD 支 equity → venue 原生 USD 权益不动（非币量 venue——
//     折算面结构差异，币量本位令域=okx 币本簿）。

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/trading/okxexec"
)

// stableCcyNAV 判决本位稳定币集（USDT/USDC/USD≈1:1 归一——币本位
// 资产只计数量，价波不入判决）。
var stableCcyNAV = map[string]bool{"USDT": true, "USDC": true, "USD": true}

// okxStableQtyNAV okx 币量本位权益标量=稳定币数量合计（判决面唯一
// 口径）：交易户=tradingFundMap 原生币量（cashBal+stgyEq——与对拍径
// 同源零双口径）；funding/earn/dcd=fundSaveBalances usd=false 原币量；
// 在途划转=fin_transit_hold until>now() 未到期额回加（O-70660 病灶
// 根修——三分量非原子读在途瞬盲结构性归零；TTL 自过期，漏挂=漏判
// 向非误杀向）。任一分量读败=err 上抛 fail-closed（okxEq 三分量律同）。
func okxStableQtyNAV(ctx context.Context, pool *pgxpool.Pool, okcli *okxexec.Client) (float64, error) {
	if okcli == nil {
		return 0, fmt.Errorf("okx 凭据缺席")
	}
	nat, err := tradingFundMap(ctx, pool, okcli)
	if err != nil {
		return 0, fmt.Errorf("trading 币量读败: %w", err)
	}
	fs := map[[2]string]float64{}
	if err := fundSaveBalances(ctx, pool, okcli, fs, false, nil); err != nil {
		return 0, fmt.Errorf("fundsave 币量读败: %w", err)
	}
	qty := make(map[string]float64, len(nat)+len(fs))
	for ccy, v := range nat {
		qty[ccy] += v
	}
	for k, v := range fs {
		qty[k[1]] += v
	}
	if pool != nil {
		rows, err := pool.Query(ctx, `SELECT ccy, COALESCE(sum(amt),0) FROM fin_transit_hold
			WHERE until>now() GROUP BY ccy`)
		if err != nil {
			return 0, fmt.Errorf("transit 挂账读败: %w", err)
		}
		for rows.Next() {
			var ccy string
			var amt float64
			if err := rows.Scan(&ccy, &amt); err != nil {
				rows.Close()
				return 0, fmt.Errorf("transit 挂账扫败: %w", err)
			}
			qty[ccy] += amt
		}
		rows.Close()
	}
	var total float64
	for ccy, v := range qty {
		if stableCcyNAV[ccy] {
			total += v
		}
	}
	if total == 0 {
		return 0, fmt.Errorf("稳定币量零读（分量全缺——fail-closed 不虚构判据）")
	}
	return total, nil
}
