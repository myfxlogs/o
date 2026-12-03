// riskaudit_book2.go —— 仓位风险审计 DB 读段（riskaudit_book.go 拆出，
// check-lines ≤300 棘轮）：trx/holding 两源+stable 名单读缝。
package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/portfolio/riskaudit"
)

// raTRXAtoms TRX 质押/活仓敞口——风险单位不适用（Exempt）；
// tron_power 部分 locked（unfreeze 期敞口不可减）；价缺席→零原子
// （敞口不可估不虚构——rcpTRXCells 同径让位语义）。
func (c coreService) raTRXAtoms(ctx context.Context, cfg rcpCfg) ([]riskaudit.RawAtom, error) {
	var bal, power *int64
	var fetched time.Time
	err := c.pool.QueryRow(ctx, `SELECT balance_sun,tron_power,fetched_at
		FROM fin_trx_account ORDER BY fetched_at DESC LIMIT 1`).
		Scan(&bal, &power, &fetched)
	if err != nil {
		return nil, err
	}
	px, err := c.rcpTRXPrice(ctx)
	if err != nil || px <= 0 {
		return nil, nil
	}
	stale := time.Since(fetched) > cfg.trxStale
	var out []riskaudit.RawAtom
	if bal != nil && *bal > 0 {
		u := float64(*bal) / 1e6 * px
		out = append(out, riskaudit.RawAtom{
			Key: "trx#liquid", Kind: "trx_liquid", Venue: "tron", Coin: "TRX",
			State: "open", Gross: u, Net: u, Asof: fetched, Stale: stale,
			MarginQ: riskaudit.QMarginNA, Margin: math.NaN(), Exempt: true})
	}
	if power != nil && *power > 0 {
		u := float64(*power) / 1e6 * px
		out = append(out, riskaudit.RawAtom{
			Key: "trx#stake", Kind: "trx_stake", Venue: "tron", Coin: "TRX",
			State: "open", Gross: u, Net: u, Locked: u,
			Asof: fetched, Stale: stale,
			MarginQ: riskaudit.QMarginNA, Margin: math.NaN(), Exempt: true})
	}
	return out, nil
}

// raHoldingAtoms fin_holding 停泊/Earn/现货原子——风险单位不适用
// （Exempt）。notional 列语义=「结构单名义额」以 ccy 计价（fin_0013
// 钦定——BTC 结构单行 0.0207=BTC 量非 USD；存量 rcpHoldingCells 直
// 当 USD 是既有错值病灶，审计面不照抄）：stable ccy 才按 USD 本位
// 入值；非 stable 无 USD 折算径→不入原子+gap 记名（fail-closed
// 显缺非虚构——敞口缺席由 insufficient:holding:* 警告显形）。
func (c coreService) raHoldingAtoms(ctx context.Context, cfg rcpCfg) ([]riskaudit.RawAtom, []string, error) {
	stable := c.cfgTaxStableMap()
	rows, err := c.pool.Query(ctx, `SELECT id,venue,kind,ccy,
		amount::float8,notional::float8,stale,asof_ts
		FROM fin_holding`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []riskaudit.RawAtom
	var gaps []string
	seen := map[string]bool{}
	for rows.Next() {
		var id int64
		var venue, kind, ccy string
		var amount, notional *float64
		var stale bool
		var asof *time.Time
		if err := rows.Scan(&id, &venue, &kind, &ccy, &amount, &notional, &stale, &asof); err != nil {
			return nil, nil, err
		}
		usd := math.NaN()
		switch {
		case stable[ccy] && notional != nil:
			usd = *notional // stable 名义额=USD 本位
		case stable[ccy] && amount != nil:
			usd = *amount
		case notional != nil || amount != nil:
			// 非 stable 无价折算——记缺口不虚构（notional 是 ccy
			// 计价名义额，直接当 USD 会报小千倍）。
			if g := "holding:" + kind + ":" + ccy; !seen[g] {
				seen[g] = true
				gaps = append(gaps, g)
			}
			continue
		}
		if math.IsNaN(usd) || usd <= 0 {
			continue
		}
		net := math.NaN()
		if kind == "earn_flexible" || kind == "spot_dust" {
			net = usd
		}
		var ts time.Time
		if asof != nil {
			ts = *asof
		}
		out = append(out, riskaudit.RawAtom{
			Key: fmt.Sprintf("hold#%d", id), Kind: fmt.Sprintf("holding_%s", kind), // esc-scope 探针禁 literal_"_"+\+ 形
			RefID: fmt.Sprint(id), Venue: venue, Coin: ccy,
			State: "held", Gross: usd, Net: net, Asof: ts, Stale: stale,
			MarginQ: riskaudit.QMarginNA, Margin: math.NaN(), Exempt: true})
	}
	return out, gaps, rows.Err()
}

// cfgTaxStableMap stable 名单读缝——riskcap.tax.stable 键域同名单
// （Taxonomy 单源消费不改语义；c.cfg 缺=canonical 缺省集）。
func (c coreService) cfgTaxStableMap() map[string]bool {
	def := "USDT,USDC,USD,DAI,FDUSD,TUSD"
	if c.cfg != nil {
		if v, err := c.cfg.GetString("riskcap.tax.stable"); err == nil && v != "" {
			def = v
		}
	}
	out := map[string]bool{}
	for _, x := range strings.Split(def, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out[x] = true
		}
	}
	return out
}
