// allocin_beat.go —— 引擎输入卡 shadow 慢拍（工单O-54616 波次二
// D1——组合层 allocator 的机器可读输入首跑）。
//
//	族枚举=evlSubjects 同口径三源并集直引（禁第二套枚举——漂移=
//	两卡不符自相矛盾）；逐族六维装配→allocin.Assemble 纯函数→
//	一行量表 ticket='alloc_inputs' 全谱机读+gaugeDue 纹闸抑频。
//	输出=卡读数+每维 quality 四态——零闸接零决策（spec 禁线：
//	D1 纯输入装配，消费归 D2 shadow allocator）。
//	数据缺=卡照样出+quality 标缺——卡的存在性不依赖数据完整性。
//	口径全钉 docs/designs/allocator-inputs.md——本件零第二口径。
package main

import (
	"context"
	"strings"
	"time"

	"o/internal/portfolio/allocin"
)

// ainCfg 输入卡阈值面——全 config 键（allocin.*），缺省=canonical
// 初值（app_config 可热调免重启；键未设=用册定初值非临时猜值）。
type ainCfg struct {
	beatEvery    time.Duration
	partRate     float64 // capacity 参与率（canonical 缺省 0.01）
	volDays      int     // vol24h 平均窗（canonical 缺省 7）
	minBars      int     // vol 最小棒数（canonical 缺省 3）
	volStale     time.Duration
	stratExitBps float64
	cfdExitBps   float64
	gridExitBps  float64
	sigmaDays    int // grid σ_d 回看棒数（canonical 缺省 14）
}

func (c coreService) ainCfg() ainCfg {
	f := func(k string, def float64) float64 {
		if c.cfg != nil {
			if v, err := c.cfg.GetFloat("allocin." + k); err == nil {
				return v
			}
		}
		return def
	}
	i := func(k string, def int64) int {
		if c.cfg != nil {
			if v, err := c.cfg.GetInt("allocin." + k); err == nil {
				return int(v)
			}
		}
		return int(def)
	}
	return ainCfg{
		beatEvery:    time.Duration(i("beat_hours", 20)) * time.Hour,
		partRate:     f("capacity.participation", 0.01),
		volDays:      i("capacity.vol_days", 7),
		minBars:      i("capacity.min_bars", 3),
		volStale:     time.Duration(i("capacity.vol_stale_hours", 72)) * time.Hour,
		stratExitBps: f("liq.strat_exit_bps", 10),
		cfdExitBps:   f("liq.cfd_exit_bps", 15),
		gridExitBps:  f("liq.grid_exit_bps", 20),
		sigmaDays:    i("liq.grid_sigma_days", 14),
	}
}

// ainBot launched 网格 bot 成员原料（相关性维成员解析+簇判定）。
type ainBot struct {
	id     string
	venue  string
	instID string
}

// ainRow 单族卡产出（喂 note+指纹）。
type ainRow struct {
	card allocin.Card
}

// allocinBeat 输入卡 shadow 拍——枚举→六维装配→量表落账。
// gaugeDue 指纹同纹抑闸（证据变=纹变自报，同 evladder/riskcap 量表
// 惯例）；NAV 头注记=rcpNAV 同源直引（读败=nan 如实标）。
func (c coreService) allocinBeat(ctx context.Context) {
	cfg := c.ainCfg()
	subs, err := c.evlSubjects(ctx) // 同口径复用——禁第二套枚举
	if err != nil || len(subs) == 0 {
		return
	}
	evlCfg := c.evlCfg()
	rcpCfg := c.rcpCfgLoad()
	now := time.Now().UTC()

	// 共享面预取（每族不重复查）：相关性序列+bot 成员册+NAV。
	series, _, serr := c.rcpSeries(ctx, rcpCfg)
	if serr != nil {
		series = nil // 相关性源读败→bot 族 corr=insufficient 不虚构
	}
	bots, berr := c.ainBotMembers(ctx)
	if berr != nil {
		bots = nil
	}
	navUSD, _, _ := c.rcpNAV(ctx) // 头注记用——缺席 NaN 不让位

	var rows []ainRow
	var fps []string
	for _, s := range subs {
		in := c.ainIn(ctx, s, cfg, evlCfg, rcpCfg, series, bots, now)
		card := allocin.Assemble(in)
		rows = append(rows, ainRow{card: card})
		fps = append(fps, ainFPPart(card))
	}
	if len(rows) == 0 {
		return
	}
	fp := fpHash(fps)
	if !gaugeDue(ctx, c, "alloc_inputs", fp, cfg.beatEvery) {
		return
	}
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','alloc_inputs',$1)`,
		ainNote(fp, navUSD, rows))
}

// ainIn 单族六维原料装配——按 key 前缀派读面（纯读无写无闸接）。
func (c coreService) ainIn(ctx context.Context, s evlSubj, cfg ainCfg,
	evlCfg evladderCfg, rcpCfg rcpCfg, series map[string]map[string]float64,
	bots []ainBot, now time.Time) allocin.In {
	in := allocin.In{Key: s.key, Act: s.act}
	switch {
	case strings.HasPrefix(s.key, "strat:"):
		c.ainStratIn(ctx, s, &in, cfg, evlCfg, rcpCfg, series, bots, now)
	case strings.HasPrefix(s.key, "bot:"):
		c.ainBotIn(ctx, s, &in, cfg, evlCfg, rcpCfg, series, bots, now)
	case strings.HasPrefix(s.key, "earn:"):
		c.ainEarnIn(ctx, s, &in, cfg, evlCfg, now)
	case strings.HasPrefix(s.key, "dcd:"):
		c.ainDcdTier2In(ctx, s, &in, cfg, evlCfg)
	default:
		in.NetState, in.RiskState, in.CapState = "error", "error", "error"
		in.LiqState, in.CostState = "error", "error"
	}
	return in
}
