// fetch.go —— 五面取数件（oppsurface.go 拆出——md_* 读面+fin 假想卡
// 读面；折算纯函数全在 surface.go，本件只搬数不判词）。
package oppsurface

import (
	"context"
	"fmt"
	"strings"
	"time"

	"o/internal/research/dcd"
)

// ── 面① funding 取数 ────────────────────────────────────────────────
// fundingPrints md_funding 每 (venue,inst_id) 最新行（26h 新鲜窗——
// 陈旧 perp 费率=死面数据不入菜单）。intervalH=next_funding_ts−ts
// 实测周期（≤0/失真回落 8h BuildFunding 内兜底）。
func (r *Runner) fundingPrints(ctx context.Context) ([]FundingPrint, error) {
	rows, err := r.pool.Query(ctx, `SELECT venue,inst_id,funding_rate,
		EXTRACT(EPOCH FROM (next_funding_ts-ts))/3600.0, ts
		FROM (SELECT DISTINCT ON (venue,inst_id) venue,inst_id,funding_rate,
			next_funding_ts,ts FROM md_funding
			WHERE ts > now() - interval '26 hours' AND venue<>'sim'
			ORDER BY venue,inst_id,ts DESC) t`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FundingPrint
	for rows.Next() {
		var f FundingPrint
		var rate *float64
		var iv *float64
		if err := rows.Scan(&f.Venue, &f.InstID, &rate, &iv, &f.Ts); err != nil {
			return nil, err
		}
		f.Rate = rate
		if iv != nil {
			f.IntervalH = *iv
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ── 面② earn 取数 ───────────────────────────────────────────────────
func (r *Runner) earnQuotes(ctx context.Context) ([]EarnQuote, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT venue,ccy,rate FROM md_earn_rate WHERE venue<>'sim'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EarnQuote
	for rows.Next() {
		var e EarnQuote
		if err := rows.Scan(&e.Venue, &e.Ccy, &e.Rate); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ── 面③ dcd 取数+筛查 ───────────────────────────────────────────────
// dcdRows md_dcd_product 在架 USDT 品→dcd.ScreenYield 双条件菜单判
// （spot=md_ticks 同源——T-0171 价格源律；earn_apy=dcd.EarnAPY 锁仓币
// →USDT 回落同源单点）。统计={catalog,alive,usdt,screened,pass,
// unevaluable_data}——拒组不入菜单由计数显形（spec 验收面）。
func (r *Runner) dcdRows(ctx context.Context) ([]Row, map[string]any, error) {
	stats := map[string]any{}
	rows, err := r.pool.Query(ctx, `SELECT venue,surface,uly,product_id,direction,
		strike,expiry,annualized_yield,min_size,max_size,
		COALESCE(raw->>'quoteCcy',''),ts
		FROM md_dcd_product
		WHERE ts > now() - interval '72 hours' AND venue<>'sim'
		  AND (expiry IS NULL OR expiry > now())`)
	if err != nil {
		return nil, stats, err
	}
	type prodRow struct {
		venue, surface, uly, pid, dir, qc string
		strike, apr, minS, maxS           *float64
		expiry                            *time.Time
		ts                                time.Time
	}
	var prods []prodRow
	for rows.Next() {
		var p prodRow
		if err := rows.Scan(&p.venue, &p.surface, &p.uly, &p.pid, &p.dir,
			&p.strike, &p.expiry, &p.apr, &p.minS, &p.maxS, &p.qc, &p.ts); err != nil {
			rows.Close()
			return nil, stats, err
		}
		prods = append(prods, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, stats, err
	}
	stats["catalog"] = len(prods)

	yp := dcd.YieldParams{
		AnchorMult: r.cfgFloatOr("research.dcd.yield_anchor_mult", 1.15),
		APRMul:     r.cfgFloatOr("research.dcd.yield_apr_mult", 3),
		AnchorPx:   r.cfgFloatOr("research.dcd.yield_anchor_px", 0),
	}
	spotCache := map[string]float64{}
	earnCache := map[string]*float64{}
	var out []Row
	var alive, usdtN, screened, passN, dataMiss int
	for _, p := range prods {
		alive++
		// USDT 计价闸（quoteCcy 列缺席回落 product_id 段解析——与 dcd
		// 臂 scanSurface USDT 闸同口径）。
		qc := p.qc
		if qc == "" {
			qc = quoteCcyOf(p.pid)
		}
		if qc != "USDT" {
			continue
		}
		usdtN++
		prod := dcd.Product{ProductID: p.pid, Uly: p.uly, QuoteCcy: qc,
			Direction: p.dir}
		if p.strike != nil {
			prod.Strike = *p.strike
		}
		if p.apr != nil {
			prod.AnnualizedYield = *p.apr
		}
		if p.minS != nil {
			prod.MinSize = *p.minS
		}
		if p.maxS != nil {
			prod.MaxSize = *p.maxS
		}
		if p.expiry != nil {
			prod.Expiry = *p.expiry
		}
		spot, ok := spotCache[p.uly]
		if !ok {
			spot = dcd.SpotPx(ctx, r.pool, p.uly) // 同源单点——归一序/union 语义零漂移
			spotCache[p.uly] = spot
		}
		locked := dcd.LockedCcy(prod)
		earnAPY, ok2 := earnCache[locked]
		if !ok2 {
			earnAPY = dcd.EarnAPY(ctx, r.pool, locked)
			earnCache[locked] = earnAPY
		}
		screened++
		earnV := 0.0
		if earnAPY != nil {
			earnV = *earnAPY
		}
		pass, reason := dcd.ScreenYield(prod, spot, earnV, yp)
		if !pass {
			if reason == "spot_missing" || reason == "earn_rate_absent" ||
				reason == "expiry_missing" || reason == "strike_missing" {
				dataMiss++
			}
			continue
		}
		passN++
		out = append(out, BuildDCD([]DCDScreened{{
			Venue: p.venue, ProductID: p.pid, Direction: p.dir,
			APR: prod.AnnualizedYield, MaxSize: prod.MaxSize,
			EarnAPY: earnV, Ts: p.ts,
		}})...)
	}
	stats["alive"] = alive
	stats["usdt_quote"] = usdtN
	stats["screened"] = screened
	stats["emitted"] = len(out)
	stats["pass"] = passN
	stats["data_missing"] = dataMiss
	return out, stats, nil
}

// quoteCcyOf product_id 段解析回落（'BTC-USDT-261101-92000-C' 族
// ——第二段即计价币；解析失败返空=USDT 闸拒）。
func quoteCcyOf(pid string) string {
	parts := strings.Split(pid, "-")
	if len(parts) >= 2 {
		return parts[1]
	}
	return ""
}

// ── 面④ spread 取数 ────────────────────────────────────────────────
// spreadRows md_ticks 全 venue 最新行→CanonKey 分组（okx 集先行
// 自举——CFD 侧 USD 尾剥仅当结果∈okx 集才配，宁缺勿滥）→BuildSpread
// 可执行边折算。fee/horizon=research.oppsurface.spread_* 热启。
func (r *Runner) spreadRows(ctx context.Context) ([]Row, error) {
	rows, err := r.pool.Query(ctx, `SELECT venue,inst_id,bid,ask,last,recv_ts
		FROM md_ticks WHERE last>0 AND venue<>'sim'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ticks []VenueTick
	for rows.Next() {
		var t VenueTick
		var bid, ask *float64
		if err := rows.Scan(&t.Venue, &t.InstID, &bid, &ask, &t.Last, &t.RecvTS); err != nil {
			return nil, err
		}
		if bid != nil {
			t.Bid = *bid
		}
		if ask != nil {
			t.Ask = *ask
		}
		ticks = append(ticks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// okx canon 键集自举（CFD 归一判据源——先归一 okx 侧再判 CFD）。
	okxSet := map[string]bool{}
	for _, t := range ticks {
		if t.Venue == "okx" {
			okxSet[CanonKey(t.InstID, nil)] = true
		}
	}
	for i := range ticks {
		ticks[i].Canon = CanonKey(ticks[i].InstID, okxSet)
	}
	fee := r.cfgFloatOr("research.oppsurface.spread_fee_bps", 10)
	hz := r.cfgFloatOr("research.oppsurface.spread_horizon_days", 7)
	return BuildSpread(ticks, fee, hz, time.Now()), nil
}

// ── 面⑤ hypothesis 取数 ────────────────────────────────────────────
// hypothesisRows fin_opp_hypothesis 未决卡（proposed+parked——
// adopted/dismissed=已裁终态不入菜单；parked=冻结待对照仍未定价）。
func (r *Runner) hypothesisRows(ctx context.Context) ([]HypothesisCard, error) {
	if r.fin == nil {
		return nil, fmt.Errorf("fin 池未挂")
	}
	rows, err := r.fin.Query(ctx, `SELECT id,venue,surface,family
		FROM fin_opp_hypothesis WHERE state IN ('proposed','parked')
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HypothesisCard
	for rows.Next() {
		var h HypothesisCard
		if err := rows.Scan(&h.ID, &h.Venue, &h.Surface, &h.Family); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
