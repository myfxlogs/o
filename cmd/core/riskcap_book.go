// riskcap_book.go —— 组合风险帽 DB 读段（工单O-54610）：NAV 权益源
// +敞口原子装配（position/bot/holding/cmc_pos/trx_stake 五源扫表
// 驱动）+保证金账户读面。纯读无写无闸接——判读全归 riskcap 纯函数。
package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/portfolio/portcap"
)

// rcpNAV NAV 权益源——md_equity_curve ccy='NAV' 最新帧（books_beat
// 同源先例）；缺席/读败→navOK=false 让位不虚构。
func (c coreService) rcpNAV(ctx context.Context) (float64, bool, error) {
	var eq *float64
	if err := c.pool.QueryRow(ctx, `SELECT equity::float8 FROM md_equity_curve
		WHERE ccy='NAV' ORDER BY ts DESC LIMIT 1`).Scan(&eq); err != nil {
		return 0, false, err
	}
	if eq == nil || math.IsNaN(*eq) || *eq <= 0 {
		return 0, false, nil
	}
	return *eq, true, nil
}

// rcpDirSign 策略 direction→净方向符号——单腿 perp 精确匹配；
// 多腿/对冲构型=0（delta-neutral 不虚构方向，gross 仍计）。
func rcpDirSign(direction string) float64 {
	switch direction {
	case "short_perp":
		return -1
	case "long_perp":
		return 1
	}
	return 0
}

// rcpBaseCoin inst_id→基础币名——剥 venue 后缀与分隔符
// （BTC-USDT-SWAP→BTC、TRX-USDT→TRX、TRXUSD→TRX、XAUUSD→XAU）。
func rcpBaseCoin(inst string) string {
	base := inst
	for _, suf := range []string{"-USDT-SWAP", "-SWAP", "-PERP", "-SPOT", "-USDT", "-USDC"} {
		base = strings.TrimSuffix(base, suf)
	}
	if i := strings.IndexAny(base, "-#/"); i > 0 {
		base = base[:i]
	}
	for _, q := range []string{"USD", "USDT", "USDC"} {
		if strings.HasSuffix(base, q) && len(base) > len(q) {
			base = strings.TrimSuffix(base, q)
			break
		}
	}
	return base
}

// rcpCells 敞口原子装配——五源并集（扫表驱动禁硬编码名单）。
// 单源读败→跳过该源+gaps 记名（部分报告优于全帧让位——缺口
// fail-closed 由 insufficient 标注不虚构）。
func (c coreService) rcpCells(ctx context.Context, cfg rcpCfg) ([]portcap.Cell, []string, error) {
	var cells []portcap.Cell
	var gaps []string
	add := func(name string, fn func() ([]portcap.Cell, error)) {
		rows, err := fn()
		if err != nil {
			gaps = append(gaps, "cell:"+name)
			return
		}
		cells = append(cells, rows...)
	}
	add("position", func() ([]portcap.Cell, error) { return c.rcpPositionCells(ctx) })
	add("bot", func() ([]portcap.Cell, error) { return c.rcpBotCells(ctx, cfg) })
	add("holding", func() ([]portcap.Cell, error) { return c.rcpHoldingCells(ctx, cfg) })
	add("cmc_pos", func() ([]portcap.Cell, error) { return c.rcpCMCCells(ctx, cfg) })
	add("trx", func() ([]portcap.Cell, error) { return c.rcpTRXCells(ctx, cfg) })
	return cells, gaps, nil
}

// rcpPositionCells fin_position 未闭合仓——venue/direction 经
// fin_strategy 联（strategy_ref 可空→venue='unknown' 如实桶）。
func (c coreService) rcpPositionCells(ctx context.Context) ([]portcap.Cell, error) {
	rows, err := c.pool.Query(ctx, `SELECT COALESCE(s.venue,'unknown'),
		p.inst_id, p.notional_usd::float8, COALESCE(s.direction,'')
		FROM fin_position p LEFT JOIN fin_strategy s ON p.strategy_ref=s.id
		WHERE p.state<>'closed'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []portcap.Cell
	for rows.Next() {
		var venue, inst, dir string
		var usd float64
		if err := rows.Scan(&venue, &inst, &usd, &dir); err != nil {
			return nil, err
		}
		out = append(out, portcap.Cell{Venue: venue, Coin: rcpBaseCoin(inst),
			Kind: "position", USD: usd, NetUSD: usd * rcpDirSign(dir)})
	}
	return out, rows.Err()
}

// rcpBotCells launched 网格 bot——最新快照 investment 为占用资本；
// 方向不可测（库存偏置未测）→NetUSD=NaN 计 UnmeasUSD 不虚构；
// 快照超龄→Stale 剔除出帽对照。
func (c coreService) rcpBotCells(ctx context.Context, cfg rcpCfg) ([]portcap.Cell, error) {
	rows, err := c.pool.Query(ctx, `SELECT b.venue, b.inst_id, e.investment::float8,
		e.ts FROM fin_bot_order b
		JOIN LATERAL (SELECT investment, ts FROM fin_bot_equity_snap s
			WHERE s.bot_id=b.id ORDER BY s.ts DESC LIMIT 1) e ON true
		WHERE b.state='launched'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []portcap.Cell
	for rows.Next() {
		var venue, inst string
		var inv *float64
		var ts time.Time
		if err := rows.Scan(&venue, &inst, &inv, &ts); err != nil {
			return nil, err
		}
		if inv == nil {
			continue
		}
		out = append(out, portcap.Cell{Venue: venue, Coin: rcpBaseCoin(inst),
			Kind: "bot", USD: *inv, NetUSD: math.NaN(),
			Stale: now.Sub(ts) > cfg.botStale})
	}
	return out, rows.Err()
}

// rcpHoldingCells fin_holding 停泊仓——USD 折算：notional 优先；
// 稳定币 ccy 用 amount（≈USD 本位）；余币种无价→跳过不虚构
// （fail-closed——币价映射不归本件，insufficient 由缺席显形）。
func (c coreService) rcpHoldingCells(ctx context.Context, cfg rcpCfg) ([]portcap.Cell, error) {
	rows, err := c.pool.Query(ctx, `SELECT venue, kind, ccy,
		amount::float8, notional::float8, stale
		FROM fin_holding`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []portcap.Cell
	for rows.Next() {
		var venue, kind, ccy string
		var amount, notional *float64
		var stale bool
		if err := rows.Scan(&venue, &kind, &ccy, &amount, &notional, &stale); err != nil {
			return nil, err
		}
		usd := math.NaN()
		switch {
		case notional != nil:
			usd = *notional
		case cfg.tax.Stable[ccy] && amount != nil:
			usd = *amount // 稳定币≈USD 本位（USDT/USDC 挂钩口径）
		}
		if math.IsNaN(usd) || usd <= 0 {
			continue // 无价币种不虚构敞口
		}
		net := math.NaN()
		if kind == "earn_flexible" || kind == "spot_dust" {
			net = usd // 现货/活期=多头持有
		}
		out = append(out, portcap.Cell{Venue: venue, Coin: ccy,
			Kind: fmt.Sprintf("holding_%s", kind), USD: usd, NetUSD: net, Stale: stale})
	}
	return out, rows.Err()
}

// rcpCMCCells CMC CFD 持仓——每账户最新抓取批（fetched_at=账户
// max 批次内）行；名义=|qty|×评估价中值；批次超龄→全户 Stale。
func (c coreService) rcpCMCCells(ctx context.Context, cfg rcpCfg) ([]portcap.Cell, error) {
	rows, err := c.pool.Query(ctx, `SELECT p.account_id::text, p.instrument_id,
		p.direction, p.quantity::float8, p.evaluation_bid_price::float8,
		p.evaluation_ask_price::float8, p.fetched_at
		FROM fin_cmc_positions p
		JOIN (SELECT account_id, max(fetched_at) mf FROM fin_cmc_positions
			GROUP BY account_id) m
		  ON m.account_id=p.account_id AND p.fetched_at=m.mf`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []portcap.Cell
	for rows.Next() {
		var acct, inst, dir string
		var qty, bid, ask *float64
		var ts time.Time
		if err := rows.Scan(&acct, &inst, &dir, &qty, &bid, &ask, &ts); err != nil {
			return nil, err
		}
		if qty == nil {
			continue
		}
		px := math.NaN()
		switch {
		case bid != nil && ask != nil:
			px = (*bid + *ask) / 2
		case bid != nil:
			px = *bid
		case ask != nil:
			px = *ask
		}
		if math.IsNaN(px) || px <= 0 {
			continue // 无评估价不虚构名义
		}
		usd := math.Abs(*qty) * px
		net := math.NaN()
		switch strings.ToLower(dir) {
		case "buy", "long":
			net = usd
		case "sell", "short":
			net = -usd
		}
		out = append(out, portcap.Cell{Venue: "cmc", Coin: inst,
			Kind: "cmc_pos", USD: usd, NetUSD: net,
			Stale: now.Sub(ts) > cfg.cmcStale})
	}
	return out, rows.Err()
}

// rcpMargins 保证金账户读面——fin_cmc_account_summary 每账户
// 最新帧（equity=total_account_value、used=total_equity_used_in_
// margin）；超龄→Stale 剔除（cmc 断供期如实标注不虚构）。
func (c coreService) rcpMargins(ctx context.Context, cfg rcpCfg) ([]portcap.MarginAcct, error) {
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT ON (account_id)
		account_id::text, total_account_value::float8,
		total_equity_used_in_margin::float8, fetched_at
		FROM fin_cmc_account_summary ORDER BY account_id, fetched_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []portcap.MarginAcct
	for rows.Next() {
		var id string
		var eq, used *float64
		var ts time.Time
		if err := rows.Scan(&id, &eq, &used, &ts); err != nil {
			return nil, err
		}
		if eq == nil {
			continue
		}
		u := 0.0
		if used != nil {
			u = *used
		}
		out = append(out, portcap.MarginAcct{Venue: "cmc", ID: id,
			EquityUSD: *eq, UsedUSD: u, Stale: now.Sub(ts) > cfg.cmcStale})
	}
	return out, rows.Err()
}
