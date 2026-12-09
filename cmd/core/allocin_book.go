// allocin_book.go —— 引擎输入卡 DB 读段上半（工单O-54616）：
// 净收益（evladder 证据直引）+单位风险（riskcap.ResolveRUnit 直引）
// +容量（vol24h 参与率估算）+相关性（portcap HPR 同源）。
// 纯读无写无闸接——判读全归 allocin 纯函数+canonical 钦定式。
package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/portfolio/evladder"
	"o/internal/portfolio/riskcap"
)

// ainBotMembers launched 网格 bot 成员册（id/venue/inst——相关性维
// 成员解析与簇判定原料；扫表驱动禁硬编码名单）。
func (c coreService) ainBotMembers(ctx context.Context) ([]ainBot, error) {
	rows, err := c.pool.Query(ctx, `SELECT id::text, venue, inst_id
		FROM fin_bot_order WHERE state='launched' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ainBot
	for rows.Next() {
		var b ainBot
		if err := rows.Scan(&b.id, &b.venue, &b.instID); err == nil {
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

// ainEvidence 净收益维原料——evladder 证据直引（同口径复用：
// strat 实盘 MeanR(R) 优先/纸面 ret_day 回退；bot=日收益
// ret_day；earn=日利息 usd_day）。返回原始 Input 供 net/cost
// 两维共吃（bot 成本=PaperNetUSD 同源不重复查）。
func (c coreService) ainEvidence(ctx context.Context, s evlSubj,
	evlCfg evladderCfg, now time.Time) (evladder.Input, error) {
	in, _, err := c.evlEvidence(ctx, s, evlCfg, map[string]int{}, now)
	return in, err
}

// ainNetFields evladder.Input→净收益五元组（mean/unit/n/denom/state）——
// 口径钉 canonical ①+分母口径表：strat ClosedN>0→R（分母=1R USD 由
// 装配器从 ainRisk 同源取，本函数出 NaN），纸面回退 ret_day（分母=
// RetDenomUSD 在册名义聚类均值）；bot→ret_day（分母=RetDenomUSD
// 在册投资聚类均值）；earn→usd_day（绝对 USD→恒等分母 1）；
// 窗内零样本→missing。
func ainNetFields(s evlSubj, ev evladder.Input) (float64, string, int, float64, string) {
	st := ev.Stat
	switch {
	case strings.HasPrefix(s.key, "strat:"):
		if st.ClosedN > 0 {
			return st.MeanR, "R", st.ClosedN, math.NaN(), ""
		}
		if st.PaperDays > 0 {
			return ev.Cost.NetExpect, "ret_day", st.PaperDays, st.RetDenomUSD, ""
		}
	case strings.HasPrefix(s.key, "bot:"):
		if st.ClosedN > 0 {
			return st.MeanR, "ret_day", st.ClosedN, st.RetDenomUSD, ""
		}
	case strings.HasPrefix(s.key, "earn:"):
		if st.ClosedN > 0 {
			return st.MeanR, "usd_day", st.ClosedN, 1, ""
		}
	case strings.HasPrefix(s.key, "dcd:"):
		if st.ClosedN > 0 {
			return st.MeanR, "usd_day", st.ClosedN, 1, ""
		}
	}
	return 0, "", 0, math.NaN(), "missing"
}

// ainGetF riskunit 配置读面适配（riskcap.GetF 签名——cfg 缺席=全键
// 读败→ResolveRUnit 自然落 no_runit 不虚构）。
func (c coreService) ainGetF(k string) (float64, error) {
	if c.cfg == nil {
		return 0, fmt.Errorf("cfg nil")
	}
	return c.cfg.GetFloat(k)
}

// ainRisk 单位风险维——strat=ResolveRUnit 直引（stop/fric=0 只走
// 键源：fam_key→dir_stop+fric 不触发→inst_key）；bot/earn=族类
// 无 R_unit 估算器钦定 unknown（RiskState=na）。
func (c coreService) ainRisk(ctx context.Context, s evlSubj) (rUnit, uNot float64, src, state string) {
	switch {
	case strings.HasPrefix(s.key, "strat:"):
		fam := strings.TrimPrefix(s.key, "strat:")
		insts, err := c.ainStratInsts(ctx, fam)
		if err != nil {
			return 0, 0, "", "error"
		}
		var uNot float64
		for _, inst := range insts {
			r, u, src := riskcap.ResolveRUnit(c.ainGetF, fam, inst, 0, 0)
			if r > 0 {
				return r, u, src, ""
			}
			if u > uNot {
				uNot = u // r_unit 未解时 u_not 取各 inst 最大（原料保留）
			}
		}
		return 0, uNot, "no_runit", ""
	default:
		return 0, 0, "na", "na" // bot/earn 族类无估算器钦定
	}
}

// ainStratInsts 族在册 live/probe 标的集（容量/风险 inst 解析共用）。
func (c coreService) ainStratInsts(ctx context.Context, fam string) ([]string, error) {
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT inst_id FROM fin_strategy
		WHERE template_ref=$1 AND state IN ('live','probe')
		  AND template_ref NOT LIKE 'simdrill%' ORDER BY 1`, fam)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err == nil {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// ainInstV (venue,inst) 对——容量评估标的原料。
type ainInstV struct{ venue, inst string }

// ainStratPairs 族在册 live/probe (venue,inst) 对集（容量评估原料——
// venue≠okx 无 klines 源由 ainVol24h 自然落缺不计入 max）。
func (c coreService) ainStratPairs(ctx context.Context, fam string) ([]ainInstV, error) {
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT venue, inst_id FROM fin_strategy
		WHERE template_ref=$1 AND state IN ('live','probe')
		  AND template_ref NOT LIKE 'simdrill%' ORDER BY 1,2`, fam)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ainInstV
	for rows.Next() {
		var v ainInstV
		if err := rows.Scan(&v.venue, &v.inst); err == nil {
			out = append(out, v)
		}
	}
	return out, rows.Err()
}

// ainStratVenues 族在册 venue 集（流动性类判定原料）。
func (c coreService) ainStratVenues(ctx context.Context, fam string) ([]string, error) {
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT venue FROM fin_strategy
		WHERE template_ref=$1 AND template_ref NOT LIKE 'simdrill%'
		ORDER BY 1`, fam)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err == nil {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// ainCap 容量维——act=1 全纸→CapPaperOnly（canonical paper_exempt）；
// earn→state=na（产品帽无采集面 unknown）；strat/bot act>=2→
// vol_participation：cap=max_i(participation×vol24h_i)。
func (c coreService) ainCap(ctx context.Context, s evlSubj, act int,
	cfg ainCfg) (usd, vol float64, method, state string, paperOnly bool) {
	if strings.HasPrefix(s.key, "earn:") {
		return 0, 0, "", "na", false
	}
	if act <= 1 {
		return 0, 0, "", "", true // paper 期钦定 unknown
	}
	var targets []ainInstV
	switch {
	case strings.HasPrefix(s.key, "strat:"):
		fam := strings.TrimPrefix(s.key, "strat:")
		pairs, err := c.ainStratPairs(ctx, fam)
		if err != nil {
			return 0, 0, "", "error", false
		}
		targets = pairs // venue+inst 对——venue≠okx 无 klines 源自然落缺
	case strings.HasPrefix(s.key, "bot:"):
		venue, inst, ok := strings.Cut(strings.TrimPrefix(s.key, "bot:"), ":")
		if !ok {
			return 0, 0, "", "error", false
		}
		targets = append(targets, ainInstV{venue, inst})
	}
	if len(targets) == 0 {
		return 0, 0, "", "missing", false
	}
	maxVol, freshest := 0.0, time.Time{}
	for _, t := range targets {
		v, ts, err := c.ainVol24h(ctx, t.venue, t.inst, cfg)
		if err != nil {
			continue // 单标的读败跳过不虚构（余标的仍可评）
		}
		if ts.After(freshest) {
			freshest = ts
		}
		if v > maxVol {
			maxVol = v
		}
	}
	if maxVol <= 0 {
		return 0, 0, "vol_participation", "missing", false
	}
	if !freshest.IsZero() && time.Since(freshest) > cfg.volStale {
		return 0, maxVol, "vol_participation", "stale", false
	}
	return cfg.partRate * maxVol, maxVol, "vol_participation", "", false
}

// ainVol24h 日均报价额 USD——近 vol_days 个 confirm=true 1D 棒
// 报价额均值（SWAP/PERP=vol_ccy×c 折 USDT——vol_ccy 基础币量实证
// 钉死；SPOT=vol_ccy 直取 USDT——canonical 口径表）。返回均值+
// 最新棒 ts（鲜度判定原料）；读败/不足 min_bars→error。
func (c coreService) ainVol24h(ctx context.Context, venue, inst string,
	cfg ainCfg) (float64, time.Time, error) {
	rows, err := c.pool.Query(ctx, `SELECT ts, CASE
		WHEN inst_id ~ '-(SWAP|PERP)$' THEN vol_ccy * c
		ELSE vol_ccy END AS qv
		FROM md_klines
		WHERE venue=$1 AND inst_id=$2 AND bar='1D' AND confirm=true
		  AND ts > now() - make_interval(days=>$3)
		ORDER BY ts DESC LIMIT $4`, venue, inst, cfg.volDays+2, cfg.volDays)
	if err != nil {
		return 0, time.Time{}, err
	}
	defer rows.Close()
	var sum float64
	var n int
	var latest time.Time
	for rows.Next() {
		var ts time.Time
		var qv float64
		if err := rows.Scan(&ts, &qv); err != nil {
			return 0, time.Time{}, err
		}
		if n == 0 || ts.After(latest) {
			latest = ts
		}
		sum += qv
		n++
	}
	if err := rows.Err(); err != nil {
		return 0, time.Time{}, err
	}
	if n < cfg.minBars {
		return 0, latest, fmt.Errorf("vol bars %d<%d", n, cfg.minBars)
	}
	return sum / float64(n), latest, nil
}

// ainCorr 相关性维——bot=成员组件（同 venue+inst launched bot）vs
// 全组件两两 Pearson（portcap HPR 同源）；strat/earn=na（族类无
// 独立组件钦定 unknown）。
func (c coreService) ainCorr(s evlSubj, rcpCfg rcpCfg,
	bots []ainBot) (cluster string, self []string, state string) {
	if !strings.HasPrefix(s.key, "bot:") {
		return "", nil, "na"
	}
	venue, inst, ok := strings.Cut(strings.TrimPrefix(s.key, "bot:"), ":")
	if !ok {
		return "", nil, "error"
	}
	cluster = rcpCfg.tax.Cluster(rcpBaseCoin(inst), venue)
	for _, b := range bots {
		if b.venue == venue && b.instID == inst {
			self = append(self, "bot:"+b.id)
		}
	}
	return cluster, self, ""
}
