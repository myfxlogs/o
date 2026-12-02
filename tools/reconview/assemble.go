// assemble.go —— 账户级对拍装配件（工单#53947 行数闸拆分——母件
// main.go venue 现读归户+印出段；本件=行集装配+豁免扣减真源，
// 两面同口径=Runner.reconRows/trackedExempt 见件内注）。
package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger"
	"o/internal/trading/okxexec"
)

// acctReconRow 账户级对拍行（reconRow 同构+诊断列——装配与
// Runner.reconRows 同口径：归户/豁免/白名单全账户精确）。
type acctReconRow struct {
	acct, venue, ccy     string
	cf, comp, mtm, net   float64
	eq                   float64
	eqPresent            bool // venue 读面在席（mt5 类容器外径=false——eq 不可读显名非假零）
	diffQty              float64
	usdExempt, qtyExempt float64
	residUSD             float64 // 豁免后残差 USD 估值（非本位=币量残量折价）
	inWL                 bool
}

// assembleRows 账户级对拍行集装配（internal/ledger/recon_acct.go
// reconRows 同口径——组件归户 compAccount 单源/parked→earn 户、
// dcdBase→dcd 户、nativeBase+mtm→trading 户；键集=wl∪ven 并集按账户
// 滤——ven-only 键=托管尘面印出但白名单标记否）。
func assembleRows(ctx context.Context, pool *pgxpool.Pool,
	accts []ledger.AccountRow, ven map[[2]string]float64,
	wl map[[2]string]bool, parked, dcdBase, nativeBase map[[2]string]float64,
	mtmOf func(venue string) float64) ([]acctReconRow, error) {
	compOf := func(venue, sub string) string {
		return ledger.CompAccount(accts, venue, sub)
	}
	// 键集=wl∪ven 按账户归组
	keysByAcct := map[string]map[string]bool{}
	for k := range wl {
		if keysByAcct[k[0]] == nil {
			keysByAcct[k[0]] = map[string]bool{}
		}
		keysByAcct[k[0]][k[1]] = true
	}
	for k := range ven {
		if keysByAcct[k[0]] == nil {
			keysByAcct[k[0]] = map[string]bool{}
		}
		keysByAcct[k[0]][k[1]] = true
	}
	present := map[string]bool{}
	for k := range ven {
		present[k[0]] = true
	}
	for _, a := range accts {
		if a.SubType != "main" {
			present[a.ID] = true // section 型共享 venue 原子读面（production 同语义）
		}
	}
	var out []acctReconRow
	for _, a := range accts {
		if a.State != "active" {
			continue
		}
		v := ledger.VenueOf(a.ID)
		ccys := keysByAcct[a.ID]
		var sorted []string
		for c := range ccys {
			sorted = append(sorted, c)
		}
		sort.Strings(sorted)
		for _, ccy := range sorted {
			var cf float64
			if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_cashflow
				WHERE account_id=$1 AND ccy=$2 AND kind NOT IN ('earn_in','earn_out')`,
				a.ID, ccy).Scan(&cf); err != nil {
				return nil, fmt.Errorf("cashflow 读败 %s/%s: %w", a.ID, ccy, err)
			}
			var comp float64
			if compOf(v, "earn") == a.ID {
				comp += parked[[2]string{v, ccy}]
			}
			if compOf(v, "dcd") == a.ID {
				comp += dcdBase[[2]string{v, ccy}]
			}
			var mtm float64
			if compOf(v, "trading") == a.ID {
				comp += nativeBase[[2]string{v, ccy}]
				if ccy == "USDT" {
					mtm = mtmOf(v)
				}
			}
			k := [2]string{a.ID, ccy}
			eq, hasEq := ven[k]
			r := acctReconRow{
				acct: a.ID, venue: v, ccy: ccy,
				cf: cf, comp: comp, mtm: mtm, net: cf + comp + mtm,
				eq: eq, eqPresent: present[a.ID] && hasEq,
				inWL: wl[k],
			}
			r.diffQty = ledger.Diff(r.net, r.eq)
			out = append(out, r)
		}
	}
	return out, nil
}

// exemptOf 账户精确豁免扣减（trackedExempt 同语义只读版——static=锚额;
// earn_accrual_gap=interest 累计现算,破带贡献零;qty:<u> 非本位币量豁免
// 不进 USD 额;未知 resolver 回退锚 fail-closed。本件只读——破带不升件
// 仅按零计,与 Runner 判据同值）。返回 (usd豁免, qty币量豁免)。
func exemptOf(ctx context.Context, pool *pgxpool.Pool,
	venue, ccy, acct string) (float64, float64, error) {
	rows, err := pool.Query(ctx, `SELECT amount_usd, coalesce(resolver,'')
		FROM fin_known_residual WHERE venue=$1 AND ccy=$2 AND state='active' AND expires_at>now()
		  AND coalesce(account_id,'')=$3`, venue, ccy, acct)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	var usd, qty float64
	base := ccy == "USDT" || ccy == "USD"
	for rows.Next() {
		var anchor float64
		var res string
		if err := rows.Scan(&anchor, &res); err != nil {
			return 0, 0, err
		}
		if res == "" {
			usd += anchor
			continue
		}
		segs := strings.Split(res, ":")
		switch {
		case segs[0] == "qty" && !base:
			if len(segs) > 1 {
				u, _ := strconv.ParseFloat(segs[1], 64)
				qty += u
			}
		case segs[0] == "earn_accrual_gap":
			var tracked float64
			if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_cashflow
				WHERE venue=$1 AND ccy=$2 AND kind='interest'`, venue, ccy).Scan(&tracked); err != nil {
				usd += anchor // 读败回退锚（fail-closed 同 Runner 未注册语义）
				continue
			}
			if math.Abs(tracked-anchor) > math.Max(2*anchor, 25.0) {
				continue // 破带贡献零（只读面不升件——Runner 侧升件径自报）
			}
			usd += tracked
		default:
			usd += anchor // 未注册 resolver 回退锚
		}
	}
	return usd, qty, rows.Err()
}

// mtmOf 盯市偏移（mtmReader 同口径简版+simdrill 演习腿排除 O-46790①）：
// SWAP 腿按 qty_base/币量,现货腿禁推算——仅 qty_base>0 或 sz_unit=base 者计入。
func mtmOf(ctx context.Context, pool *pgxpool.Pool, cli *okxexec.Client, k [2]string) float64 {
	if k[1] != "USDT" {
		return 0 // 非本位键 venue=币数同径——mtm 只作用 USDT 偏移
	}
	rows, err := pool.Query(ctx, `SELECT l.venue,l.inst_id,l.side,l.sz,l.px,l.sz_unit,l.qty_base
		FROM fin_order_leg l JOIN fin_position p ON p.execution_id=l.execution_id
		LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.state<>'closed' AND l.state='filled' AND l.px IS NOT NULL AND (s.template_ref IS NULL OR s.template_ref NOT LIKE 'simdrill%')`)
	if err != nil {
		return 0
	}
	defer rows.Close()
	var out float64
	for rows.Next() {
		var venue, inst, side string
		var sz, entry float64
		var su *string
		var qb *float64
		if rows.Scan(&venue, &inst, &side, &sz, &entry, &su, &qb) != nil || venue != k[0] {
			continue
		}
		var now float64
		if pool.QueryRow(ctx, `SELECT v FROM (SELECT last v,ts FROM md_ticks WHERE inst_id=$1 AND venue<>'sim'
			UNION ALL SELECT px,ts FROM md_mark_index WHERE inst_id=$1) q
			ORDER BY ts DESC LIMIT 1`, inst).Scan(&now) != nil || now <= 0 {
			continue
		}
		sign := 1.0
		if side == "sell" {
			sign = -1.0
		}
		if !strings.HasSuffix(inst, "-SWAP") {
			switch {
			case qb != nil && *qb > 0:
				out += sign * *qb * now
			case su != nil && *su == "base":
				out += sign * sz * now
			}
			continue
		}
		mult := 1.0
		if cli != nil {
			if m, err := cli.InstrumentMeta(ctx, "SWAP", inst); err == nil && m.CtVal > 0 {
				mult = m.CtVal
			}
		}
		out += sign * sz * mult * (now - entry)
	}
	return out
}
