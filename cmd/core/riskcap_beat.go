// riskcap_beat.go —— 组合级风险帽 shadow 慢拍（工单O-54610 波次二
// B3——「加总起来是什么」的组合层风险语言首跑）。
//
//	四维度机读读数（venue/币种/保证金/相关性集群）→portcap.Assess
//	纯函数判定→超帽只记账（Report.Over 计数位）零动作零告警外触发
//	——shadow 期 spec 禁线：不改仓不告警（告警面=量表行层级）。
//	数据缺口 fail-closed：NAV/源缺席→Insufficient 如实标不虚构；
//	cmc 断供期→stale 标记剔除出帽对照。
//	帽值全 config 键（riskcap.*）——缺省=canonical 初值，app_config
//	热调免重启；包内零字面量（riskcap 包同律）。
package main

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"o/internal/portfolio/portcap"
)

// rcpCfg 风险帽阈值/拍距面——全 config 键注入。
type rcpCfg struct {
	caps      portcap.Caps
	tax       portcap.Taxonomy
	beatEvery time.Duration
	corrDays  int
	cmcStale  time.Duration
	trxStale  time.Duration
	botStale  time.Duration
	lockDays  int
}

// rcpCfgLoad 阈值面装配——GetFloat/GetInt/GetString 热读，缺省=
// canonical 初值（册定非临时猜值）。
func (c coreService) rcpCfgLoad() rcpCfg {
	f := func(k string, def float64) float64 {
		if c.cfg != nil {
			if v, err := c.cfg.GetFloat("riskcap." + k); err == nil {
				return v
			}
		}
		return def
	}
	i := func(k string, def int64) int {
		if c.cfg != nil {
			if v, err := c.cfg.GetInt("riskcap." + k); err == nil {
				return int(v)
			}
		}
		return int(def)
	}
	s := func(k, def string) string {
		if c.cfg != nil {
			if v, err := c.cfg.GetString("riskcap." + k); err == nil && v != "" {
				return v
			}
		}
		return def
	}
	set := func(k, def string) map[string]bool {
		out := map[string]bool{}
		for _, x := range strings.Split(s(k, def), ",") {
			if x = strings.TrimSpace(x); x != "" {
				out[x] = true
			}
		}
		return out
	}
	return rcpCfg{
		caps: portcap.Caps{
			VenueMaxPct: f("venue.max_pct", 0.60),
			CoinMaxPct:  f("coin.max_pct", 0.40),
			LockPremium: f("coin.lock_premium", 0.50),
			MarginMaxU:  f("margin.max_u", 0.50),
			MinCorrObs:  i("corr.min_obs", 10),
		},
		tax: portcap.Taxonomy{
			Stable:    set("tax.stable", "USDT,USDC,USD,DAI,FDUSD,TUSD"),
			BTC:       set("tax.btc", "BTC,WBTC"),
			CFDVenues: set("tax.cfd_venues", "cmc"),
		},
		beatEvery: time.Duration(i("beat_minutes", 30)) * time.Minute,
		corrDays:  i("corr.days", 30),
		cmcStale:  time.Duration(i("cmc_stale_minutes", 180)) * time.Minute,
		trxStale:  time.Duration(i("trx_stale_hours", 2)) * time.Hour,
		botStale:  time.Duration(i("bot_stale_hours", 24)) * time.Hour,
		lockDays:  i("lock_days", 14),
	}
}

// riskcapBeat 组合风险帽 shadow 拍——读数装配→Assess→量表落账。
// gaugeDue 指纹同纹抑闸（证据变=纹变自报，同 evladder 量表惯例）。
func (c coreService) riskcapBeat(ctx context.Context) {
	cfg := c.rcpCfgLoad()
	navUSD, navOK, err := c.rcpNAV(ctx)
	if err != nil || !navOK {
		return // NAV 缺席本帧让位（fail-closed 不虚构）
	}
	cells, gaps, err := c.rcpCells(ctx, cfg)
	if err != nil {
		return
	}
	margins, merr := c.rcpMargins(ctx, cfg)
	if merr != nil {
		margins = nil // 保证金源读败=该维 insufficient（Assess 记 margin）
		gaps = append(gaps, "margin")
	}
	series, compCluster, serr := c.rcpSeries(ctx, cfg)
	if serr != nil {
		series, compCluster = nil, nil
		gaps = append(gaps, "corr")
	}
	rep := portcap.Assess(cells, navUSD, navOK, margins, series, compCluster, cfg.tax, cfg.caps)
	rep.Insufficient = append(rep.Insufficient, gaps...)
	fp := rcpFP(rep)
	if !gaugeDue(ctx, c, "portfolio_riskcap", fp, cfg.beatEvery) {
		return
	}
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','portfolio_riskcap',$1)`,
		rcpNote(fp, rep))
}

// rcpFP 量表指纹——四维读数+帽对照全入纹（读数变=纹变自报）。
func rcpFP(r portcap.Report) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(r.OverN))
	for _, v := range r.Venue {
		b.WriteString("|v:" + v.Venue + ":" + rcpF(v.GrossUSD) + ":" + rcpF(v.Pct))
	}
	for _, cn := range r.Coin {
		b.WriteString("|c:" + cn.Coin + ":" + rcpF(cn.EffUSD) + ":" + rcpF(cn.Pct))
	}
	b.WriteString("|m:" + rcpF(r.Margin.U))
	for _, p := range r.Corr {
		if p.Enough {
			b.WriteString("|r:" + p.A + "x" + p.B + ":" + rcpF(p.Rho))
		}
	}
	return fpHash([]string{b.String()})
}

// rcpF 浮点格式化——USD 量纲≥1000 用定点无指数（机读直读），
// 小量纲用 'g'4 位；NaN/Inf 如实「nan」。
func rcpF(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "nan"
	}
	if math.Abs(v) >= 1000 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strconv.FormatFloat(v, 'g', 4, 64)
}
