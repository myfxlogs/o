// allocshadow_book.go —— shadow 分配器 DB/帧读段（工单O-60750 D2）：
// D1 alloc_inputs 帧段解析（risk/cap/corr 三维原料）+实配台账直读
// （strat notional/bot 末快照 investment/earn holding）+venue 集。
// 纯读无写无闸接——判读全归 allocshadow 纯函数+canonical 钦定式。
package main

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ashCard D1 帧段解析产——risk/cap/corr 三维应配约束原料。
// q≠ok→对应级豁免（canonical：不封顶非编值）。
type ashCard struct {
	runit   float64
	unot    float64
	riskQ   string
	capUSD  float64
	capQ    string
	cluster string
}

// ashParseF 帧段浮点解析——"nan"/空/型坏→NaN 如实缺不虚构 0。
func ashParseF(s string) float64 {
	if s == "" || s == "nan" {
		return math.NaN()
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// ashColon 冒号联字段拆——末段 q=<q> 剥出（alloc_inputs 维段契约
// =<v1>:<v2>:…:q=<q>）；返回净值列+quality。
func ashColon(v string) (vals []string, q string) {
	parts := strings.Split(v, ":")
	if n := len(parts); n > 0 && strings.HasPrefix(parts[n-1], "q=") {
		q = parts[n-1][2:]
		parts = parts[:n-1]
	}
	return parts, q
}

// ashCardSegs alloc_inputs note→fam→卡原料（evlParseSegs 通用
// k=v 解析器直引——同契段形不重造切分径）。
func ashCardSegs(note string) map[string]ashCard {
	out := map[string]ashCard{}
	for fam, kv := range evlParseSegs(note) {
		var c ashCard
		if v, q := ashColon(kv["risk"]); len(v) >= 3 {
			c.runit, c.unot, c.riskQ = ashParseF(v[0]), ashParseF(v[1]), q
		}
		if v, q := ashColon(kv["cap"]); len(v) >= 3 {
			c.capUSD, c.capQ = ashParseF(v[0]), q
		}
		if v, _ := ashColon(kv["corr"]); len(v) >= 1 && v[0] != "" && v[0] != "na" {
			c.cluster = v[0]
		}
		out[fam] = c
	}
	return out
}

// ashLastFrame 末帧量表读面——note+ts 双返（帧龄判原料）；
// 无帧→ok=false。
func (c coreService) ashLastFrame(ctx context.Context, ticket string) (string, time.Time, bool) {
	var note string
	var ts time.Time
	if err := c.pool.QueryRow(ctx, `SELECT note,ts FROM ops_event
		WHERE event='量表' AND ticket=$1 ORDER BY id DESC LIMIT 1`,
		ticket).Scan(&note, &ts); err != nil {
		return "", time.Time{}, false
	}
	return note, ts, true
}

// ashActual 实配 USD 台账直读（canonical §2 钦定三源）——
// NaN=不可读如实缺（不虚构 0：earn 非稳定币/源败皆此径）。
// stable=rcpCfg.tax.Stable 同源名单注入（禁第二份稳定币字面量）。
func (c coreService) ashActual(ctx context.Context, key string,
	stable map[string]bool) (float64, error) {
	switch {
	case strings.HasPrefix(key, "strat:"):
		fam := strings.TrimPrefix(key, "strat:")
		var v float64
		err := c.pool.QueryRow(ctx, `SELECT COALESCE(sum(notional_usd),0)::float8
			FROM fin_strategy WHERE template_ref=$1
			  AND state IN ('live','probe')
			  AND template_ref NOT LIKE 'simdrill%'`, fam).Scan(&v)
		return v, err
	case strings.HasPrefix(key, "bot:"):
		venue, inst, ok := strings.Cut(strings.TrimPrefix(key, "bot:"), ":")
		if !ok {
			return math.NaN(), fmt.Errorf("bot key 形不符 %q", key)
		}
		var v *float64
		err := c.pool.QueryRow(ctx, `SELECT sum(inv) FROM (
			SELECT DISTINCT ON (e.bot_id) e.investment::float8 AS inv
			FROM fin_bot_equity_snap e JOIN fin_bot_order b ON e.bot_id=b.id
			WHERE b.venue=$1 AND b.inst_id=$2 AND b.state='launched'
			ORDER BY e.bot_id, e.ts DESC) x`, venue, inst).Scan(&v)
		if err != nil {
			return math.NaN(), err
		}
		if v == nil {
			return 0, nil // launched 零快照=如实零实配（源在零行非缺）
		}
		return *v, nil
	case strings.HasPrefix(key, "dcd:"):
		// O-71170 DCD tier2 实配=伞下非终态仓名义合计（本金占用——
		// notional_usd 本即 USD 域无折算缺口；零仓=如实零实配）。
		var v float64
		err := c.pool.QueryRow(ctx, `SELECT COALESCE(sum(p.notional_usd),0)::float8
			FROM fin_position p JOIN fin_strategy s ON s.id=p.strategy_ref
			WHERE s.template_ref='earn_tier2'
			  AND p.state NOT IN ('closed','orphaned')`).Scan(&v)
		return v, err
	case strings.HasPrefix(key, "earn:"):
		venue, product, ok := strings.Cut(strings.TrimPrefix(key, "earn:"), ":")
		if !ok {
			return math.NaN(), fmt.Errorf("earn key 形不符 %q", key)
		}
		rows, err := c.pool.Query(ctx, `SELECT ccy, amount::float8 FROM fin_holding
			WHERE venue=$1 AND kind='earn_flexible' AND product=$2`, venue, product)
		if err != nil {
			return math.NaN(), err
		}
		defer rows.Close()
		var sum float64
		for rows.Next() {
			var ccy string
			var amt float64
			if err := rows.Scan(&ccy, &amt); err != nil {
				return math.NaN(), err
			}
			if !stable[ccy] {
				return math.NaN(), nil // 非稳定币=不实配折算（canonical——NaN 如实缺）
			}
			sum += amt
		}
		return sum, rows.Err()
	}
	return math.NaN(), fmt.Errorf("未知主体前缀 %q", key)
}

// ashVenues 族实配 venue 集——strat=在册 venue distinct；bot/earn
// =key 前缀 venue 单元集（canonical 钦定三源，禁第二口径）。
func (c coreService) ashVenues(ctx context.Context, key string) []string {
	switch {
	case strings.HasPrefix(key, "strat:"):
		fam := strings.TrimPrefix(key, "strat:")
		vs, err := c.ainStratVenues(ctx, fam)
		if err != nil {
			return nil // 读败=venue 级豁免（ven_miss 注 insuff——不编 venue）
		}
		return vs
	case strings.HasPrefix(key, "bot:"), strings.HasPrefix(key, "earn:"),
		strings.HasPrefix(key, "dcd:"):
		if v, _, ok := strings.Cut(key[strings.IndexByte(key, ':')+1:], ":"); ok && v != "" {
			return []string{v}
		}
	}
	return nil
}
