// riskcap_trx.go —— TRON 质押敞口读面（riskcap_book.go 拆出——
// check-lines ≤300 棘轮）：账户快照+TRX 价两源，锁仓原料
// (LockedUSD/LockDays) 由本件供给。
package main

import (
	"context"
	"time"

	"o/internal/portfolio/portcap"
)

// rcpTRXCells TRON 质押敞口——最新账户快照：总 TRX=(balance+
// tron_power)/1e6×TRX 价；锁定=tron_power 部分（unfreeze 14d
// 期间敞口不可减→LockedUSD+LockDays 原料）。价缺席→USD=NaN
// 单元跳过（fail-closed 不虚构市值）。
func (c coreService) rcpTRXCells(ctx context.Context, cfg rcpCfg) ([]portcap.Cell, error) {
	var bal, power *int64
	var unfrozen []byte
	var fetched time.Time
	err := c.pool.QueryRow(ctx, `SELECT balance_sun, tron_power, unfrozen, fetched_at
		FROM fin_trx_account ORDER BY fetched_at DESC LIMIT 1`).
		Scan(&bal, &power, &unfrozen, &fetched)
	if err != nil {
		return nil, err // 表缺席/无行=源缺席让位（err 上抛由调用层判）
	}
	px, err := c.rcpTRXPrice(ctx)
	if err != nil || px <= 0 {
		return nil, nil // TRX 价缺席→零单元（敞口不可估不虚构）
	}
	stale := time.Since(fetched) > cfg.trxStale
	var out []portcap.Cell
	if bal != nil {
		liqUSD := float64(*bal) / 1e6 * px
		out = append(out, portcap.Cell{Venue: "tron", Coin: "TRX",
			Kind: "trx_liquid", USD: liqUSD, NetUSD: liqUSD, Stale: stale})
	}
	if power != nil && *power > 0 {
		stakeUSD := float64(*power) / 1e6 * px
		out = append(out, portcap.Cell{Venue: "tron", Coin: "TRX",
			Kind: "trx_stake", USD: stakeUSD, NetUSD: stakeUSD,
			LockedUSD: stakeUSD, LockDays: cfg.lockDays, Stale: stale})
	}
	return out, nil
}

// rcpTRXPrice TRX 现价——md_klines TRX-USDT 1D 末棒收盘（SWAP 兜底）；
// 读败/无行→0 让位。
func (c coreService) rcpTRXPrice(ctx context.Context) (float64, error) {
	for _, inst := range []string{"TRX-USDT", "TRX-USDT-SWAP"} {
		var px *float64
		if err := c.pool.QueryRow(ctx, `SELECT c::float8 FROM md_klines
			WHERE venue='okx' AND inst_id=$1 AND bar='1D' AND confirm=true
			ORDER BY ts DESC LIMIT 1`, inst).Scan(&px); err == nil && px != nil && *px > 0 {
			return *px, nil
		}
	}
	return 0, nil
}
