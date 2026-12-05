// riskaudit_book.go —— 仓位风险审计 DB 读段（工单O-54618 B4）：
// 五源原子装配（position/bot/cmc_pos/trx/holding——扫表驱动禁硬编码
// 名单）+Finalize 风险换算+NAV/保证金读面。纯读无写无闸接——
// 判态/标签全归 riskaudit 纯函数单源，本件不平行口径。
package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/platform/excell"
	"o/internal/platform/legset"
	"o/internal/portfolio/riskaudit"
)

// raDirIn dir 单腿 R_unit 运行时算入参——与 riskunit_shadow/sizing
// 同径（lifecycle.dir.stop_frac/lifecycle.friction_rt 覆写，缺省
// legset 单源）——修掉「审计因 0 入参必然 no_runit」假缺口。
func (c coreService) raDirIn() (stop, fric float64) {
	stop, fric = legset.DirStopDefFrac, legset.DirFricRtDefFrac
	if c.cfg != nil {
		if v, err := c.cfg.GetFloat("lifecycle.dir.stop_frac"); err == nil && v > 0 {
			stop = v
		}
		if v, err := c.cfg.GetFloat("lifecycle.friction_rt"); err == nil && v > 0 {
			fric = v
		}
	}
	return
}

// raAtoms 五源原子装配——单源读败→跳过+gaps 记名（部分报告优于
// 全帧让位，缺口由 insufficient_input 类质量标显形不虚构）。
func (c coreService) raAtoms(ctx context.Context, cfg rcpCfg) ([]riskaudit.RawAtom, []string) {
	var atoms []riskaudit.RawAtom
	var gaps []string
	add := func(name string, fn func() ([]riskaudit.RawAtom, []string, error)) {
		rows, gs, err := fn()
		if err != nil {
			gaps = append(gaps, "atom:"+name)
			return
		}
		atoms = append(atoms, rows...)
		gaps = append(gaps, gs...)
	}
	add("position", func() ([]riskaudit.RawAtom, []string, error) {
		rows, err := c.raPositionAtoms(ctx)
		return rows, nil, err
	})
	add("bot", func() ([]riskaudit.RawAtom, []string, error) {
		rows, err := c.raBotAtoms(ctx, cfg)
		return rows, nil, err
	})
	add("cmc_pos", func() ([]riskaudit.RawAtom, []string, error) {
		rows, err := c.raCMCAtoms(ctx, cfg)
		return rows, nil, err
	})
	add("trx", func() ([]riskaudit.RawAtom, []string, error) {
		rows, err := c.raTRXAtoms(ctx, cfg)
		return rows, nil, err
	})
	add("holding", func() ([]riskaudit.RawAtom, []string, error) {
		return c.raHoldingAtoms(ctx, cfg)
	})
	add("external", func() ([]riskaudit.RawAtom, []string, error) {
		rows, err := c.raExternalAtoms(ctx)
		return rows, nil, err
	})
	return atoms, gaps
}

// raPositionAtoms fin_position 未闭合仓——fam/venue/direction 联
// fin_strategy；dir stop/fric 同径注入（ResolveRUnit 单源消费）；
// margin 无持久化/现读源→1x 名义保守 proxy 不冒充 exact。
func (c coreService) raPositionAtoms(ctx context.Context) ([]riskaudit.RawAtom, error) {
	stop, fric := c.raDirIn()
	rows, err := c.pool.Query(ctx, `SELECT p.id,p.inst_id,COALESCE(s.template_ref,''),
		COALESCE(s.venue,''),COALESCE(s.direction,''),p.notional_usd::float8,
		p.state,p.opened_at
		FROM fin_position p LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.state<>'closed'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []riskaudit.RawAtom
	for rows.Next() {
		var id int64
		var inst, fam, venue, dir, state string
		var usd float64
		var opened time.Time
		if err := rows.Scan(&id, &inst, &fam, &venue, &dir, &usd, &state, &opened); err != nil {
			return nil, err
		}
		unitIsR := false
		if sh, ok := excell.LegShapeOf(fam); ok && sh == excell.ShapeDCD {
			unitIsR = true // DCD premium 有界族（B1 premium 口径——riskcap.In.UnitIsR 同构）
		}
		mq, margin := riskaudit.QMarginProxy, usd // 无可靠 perp margin 源→1x 名义上限保守代理
		if unitIsR {
			mq, margin = riskaudit.QMarginNA, math.NaN() // premium 买入无保证金面
		}
		// 净方向仅单腿 perp 可测——多腿/空方向/DCD=NaN+direction_unmeasured
		// （rcpDirSign 的 0 是「中性」语义，乘进净额会伪成精确 0）。
		net := math.NaN()
		if s := rcpDirSign(dir); s != 0 {
			net = usd * s
		}
		out = append(out, riskaudit.RawAtom{
			Key: fmt.Sprintf("pos#%d", id), Kind: "position", RefID: fmt.Sprint(id),
			Fam: fam, Venue: venue, Inst: inst, Coin: rcpBaseCoin(inst),
			Dir: dir, State: state, Gross: usd, Net: net,
			Asof: opened, Margin: margin, MarginQ: mq,
			UnitIsR: unitIsR, Stop: stop, Fric: fric,
		})
	}
	return out, rows.Err()
}

// raBotAtoms launched 网格 bot——unit_notional 优先 last_details.
// singleAmt×md_klines 1D 确认收盘（同 venue/inst）；不可得=
// investment/gridNum 估算+UnitEst 标（禁把通用种子当层名义）。
// 方向不可测（库存偏置未测）→Net=NaN 如实缺；快照超龄→Stale。
func (c coreService) raBotAtoms(ctx context.Context, cfg rcpCfg) ([]riskaudit.RawAtom, error) {
	// last_details 可空/params.gridNum 键缺→JSON 取值为 NULL，直扫 string
	// 会整源读败（同族坑——scan NULL=error）——COALESCE 收编为空串走解析兜底。
	rows, err := c.pool.Query(ctx, `SELECT b.id,b.venue,b.inst_id,COALESCE(s.template_ref,''),
		e.investment::float8,e.ts,COALESCE(b.last_details->>'singleAmt',''),
		COALESCE(b.params->>'gridNum','')
		FROM fin_bot_order b
		JOIN LATERAL (SELECT investment,ts FROM fin_bot_equity_snap s
			WHERE s.bot_id=b.id ORDER BY s.ts DESC LIMIT 1) e ON true
		LEFT JOIN fin_strategy s ON s.id=b.strategy_id
		WHERE b.state='launched'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	type bRow struct {
		a     riskaudit.RawAtom
		venue string
		inst  string
		inv   float64
		gn    string
		sa    string
	}
	var brs []bRow
	for rows.Next() {
		var id int64
		var venue, inst, fam, sa, gn string
		var inv *float64
		var ts time.Time
		if err := rows.Scan(&id, &venue, &inst, &fam, &inv, &ts, &sa, &gn); err != nil {
			return nil, err
		}
		if inv == nil || *inv <= 0 {
			continue
		}
		brs = append(brs, bRow{venue: venue, inst: inst, inv: *inv, sa: sa, gn: gn,
			a: riskaudit.RawAtom{
				Key: fmt.Sprintf("bot#%d", id), Kind: "bot", RefID: fmt.Sprint(id),
				Fam: fam, Venue: venue, Inst: inst, Coin: rcpBaseCoin(inst),
				State: "launched", Gross: *inv, Net: math.NaN(),
				Asof: ts, Stale: now.Sub(ts) > cfg.botStale,
				MarginQ: riskaudit.QMarginNA, Margin: math.NaN(),
			}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []riskaudit.RawAtom
	for _, br := range brs {
		a := br.a
		uNot, est := c.raBotUnit(ctx, br.venue, br.inst, br.sa, br.gn, br.inv)
		a.UNot, a.UnitEst = uNot, est
		out = append(out, a)
	}
	return out, nil
}

// raBotUnit 网格层名义解析——singleAmt×参考价优先；兜底
// investment/gridNum 估（返回 est=true 标 unit_estimated）。
func (c coreService) raBotUnit(ctx context.Context, venue, inst, sa, gn string, inv float64) (uNot float64, est bool) {
	var amt float64
	if _, err := fmt.Sscan(sa, &amt); err == nil && amt > 0 {
		var px *float64
		if err := c.pool.QueryRow(ctx, `SELECT c::float8 FROM md_klines
			WHERE venue=$1 AND inst_id=$2 AND bar='1D' AND confirm=true
			ORDER BY ts DESC LIMIT 1`, venue, inst).Scan(&px); err == nil && px != nil && *px > 0 {
			return amt * *px, false
		}
	}
	var n float64
	if _, err := fmt.Sscan(gn, &n); err == nil && n > 0 {
		return inv / n, true
	}
	return 0, true // 层名义全不可解→走种子/1R 兜底仍标 estimated
}

// raCMCAtoms CMC 持仓——每账户最新抓取批按 account+instrument+
// direction 聚合为原子（加仓行同位合并）；margin_amount 汇总=
// exact margin 必显；无 fam→r_unit 不解析（no_runit 由 Finalize 标）。
func (c coreService) raCMCAtoms(ctx context.Context, cfg rcpCfg) ([]riskaudit.RawAtom, error) {
	// instrument_id/direction/fetched_at 全可空列——NULL 直扫 string/time
	// 会整源读败（同族坑），COALESCE/*time.Time 收编。
	rows, err := c.pool.Query(ctx, `SELECT p.account_id::text,COALESCE(p.instrument_id,''),
		COALESCE(p.direction,''),
		sum(abs(p.quantity)*COALESCE((p.evaluation_bid_price+p.evaluation_ask_price)/2,
			p.evaluation_bid_price,p.evaluation_ask_price,p.entry_price))::float8,
		sum(p.margin_amount)::float8,max(p.fetched_at)
		FROM fin_cmc_positions p
		JOIN (SELECT account_id,max(fetched_at) mf FROM fin_cmc_positions
			GROUP BY account_id) m
		  ON m.account_id=p.account_id AND p.fetched_at=m.mf
		GROUP BY p.account_id,p.instrument_id,p.direction`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []riskaudit.RawAtom
	for rows.Next() {
		var acct, inst, dir string
		var usd, margin *float64
		var ts *time.Time
		if err := rows.Scan(&acct, &inst, &dir, &usd, &margin, &ts); err != nil {
			return nil, err
		}
		asof := time.Time{}
		if ts != nil {
			asof = *ts
		}
		if usd == nil || *usd <= 0 {
			continue
		}
		net := math.NaN()
		switch strings.ToLower(dir) {
		case "buy", "long":
			net = *usd
		case "sell", "short":
			net = -*usd
		}
		mq, mv := riskaudit.QMarginMissing, math.NaN()
		if margin != nil && *margin > 0 {
			mq, mv = riskaudit.QMarginExact, *margin
		}
		out = append(out, riskaudit.RawAtom{
			Key:  fmt.Sprintf("cmc#%s:%s:%s", acct, inst, strings.ToLower(dir)),
			Kind: "cmc_pos", RefID: acct, Venue: "cmc", Inst: inst, Coin: inst,
			Dir: dir, State: "open", Gross: *usd, Net: net,
			Asof: asof, Stale: now.Sub(asof) > cfg.cmcStale,
			Margin: mv, MarginQ: mq,
		})
	}
	return out, rows.Err()
}

// raTRXAtoms/raHoldingAtoms/cfgTaxStableMap 落 riskaudit_book2.go
// （check-lines ≤300 棘轮拆件——同源读段语义零动）。
