// evladder_beat.go —— 证据→规模阶梯 shadow 首算探（工单O-54608 波次二
// C1——「证据变硬才加仓，证据变坏自动降级」的机器可执行语言首跑）。
//
//	枚举=扫表驱动禁硬编码名单：strat:<template_ref>（fin_strategy
//	live/probe/paper 在册族）∪ bot:<venue>:<inst>（fin_bot_order
//	launched 场原生网格）∪ earn:<venue>:<product>（fin_holding
//	earn_flexible 停泊）——新族部署即入闸零码改。
//	四维证据→evladder.Level→Suggest 档建议→NextTier 滞回（升档连续
//	建议帧首末跨 up_hold_hours 墙钟、降档单拍从谏——读本票
//	ops_event 史自持态，O-70500 墙钟裁定）。
//	输出=证据字段+规模建议量表行——零闸接零执行（spec 禁线：统计判据
//	禁当自动扳机，摘牌/停用归现有裁定链）。
//	消费 B1 canonical（riskunit-canonical.md）：档界语义引用不重造，
//	R_unit 未决族如实记「R_unit=待 B1」不虚构 n=fE/R 值。
package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/portfolio/evladder"
)

// evlEvery 阶梯 shadow 拍节（20h——证据慢变量，同 famedge 量表惯例）。
const evlEvery = 20 * time.Hour

// evlSubj shadow 证据主体（枚举行——key=机读族键，act=实然档序数）。
type evlSubj struct {
	key string
	act int
}

// evlRow 单族 shadow 产出（喂 note+指纹+滞回史）。
type evlRow struct {
	key     string
	level   int
	reasons []string
	act     int
	rawSug  int
	sug     int
	in      evladder.Input
	extra   string // 族自定义机读附注段（k=v 空格分——仅 dcd 族产，余=""）
}

// evladderCfg 阈值面——全 config 键（evidence.ladder.*），缺省=canonical
// 初值（app_config 可热调免重启；键未设=用册定初值非临时猜值）。
type evladderCfg struct {
	th          evladder.Thresh
	windowDay   int
	beatEvery   time.Duration
	upMom       float64
	dnMom       float64
	auditFrames int // O-60490 验收审计复算帧数（evl_accept 拍独享键）
}

func (c coreService) evlCfg() evladderCfg {
	f := func(k string, def float64) float64 {
		if c.cfg != nil {
			if v, err := c.cfg.GetFloat("evidence.ladder." + k); err == nil {
				return v
			}
		}
		return def
	}
	i := func(k string, def int64) int {
		if c.cfg != nil {
			if v, err := c.cfg.GetInt("evidence.ladder." + k); err == nil {
				return int(v)
			}
		}
		return int(def)
	}
	return evladderCfg{
		th: evladder.Thresh{
			MinClosedN:    i("min_closed_n", 10),
			MinEntryDays:  i("min_entry_days", 5),
			MinPaperDays:  i("min_paper_days", 10),
			MinRegimes:    i("min_regimes", 2),
			MinSurvivalD:  i("min_survival_days", 60),
			MinActiveFrac: f("min_active_frac", 0.3),
			WilsonLBReq:   f("wilson_lb_req", 0.5),
			TStatReq:      f("tstat_req", 1.645),
			UpHoldHours:   i("up_hold_hours", 48),
			CostCapLevel:  i("cost_cap_tier", int64(evladder.TierPaper)),
		},
		windowDay:   i("window_days", 90),
		beatEvery:   time.Duration(i("beat_hours", 20)) * time.Hour,
		upMom:       f("regime_up_mom", 0.03),
		dnMom:       f("regime_dn_mom", -0.03),
		auditFrames: i("audit_frames", 5),
	}
}

// evladderBeat 阶梯 shadow 拍——枚举→四维读数→判级→滞回→量表落账。
func (c coreService) evladderBeat(ctx context.Context) {
	cfg := c.evlCfg()
	subs, err := c.evlSubjects(ctx)
	if err != nil || len(subs) == 0 {
		return
	}
	regimes, err := c.evlRegimeDays(ctx, cfg)
	if err != nil {
		return // regime 读败本帧让位（窗覆盖维不可虚构）
	}
	now := time.Now().UTC()
	// 滞回史一次取回全族共享（O-70500 墙钟裁定——窗=hold+拍节+余量，
	// 读败=空史 prev=-1 首跑直通同旧 evlHistory 错径语义）。
	hist := c.evlHistoryRows(ctx, cfg, now)
	var rows []evlRow
	var fps []string
	for _, s := range subs {
		in, ex, err := c.evlEvidence(ctx, s, cfg, regimes, now)
		if err != nil {
			continue // 单族读败跳过不虚构（族数变=指纹变自报）
		}
		lv, rs := evladder.Level(in, cfg.th)
		raw := evladder.Suggest(lv, in, cfg.th)
		prev, hold := evlHistOf(hist, s.key, raw, now.Unix(), cfg.th)
		sug := evladder.NextTier(prev, raw, hold, cfg.th)
		rows = append(rows, evlRow{key: s.key, level: lv, reasons: rs,
			act: s.act, rawSug: raw, sug: sug, in: in, extra: ex})
		fps = append(fps, evlFPPart(rows[len(rows)-1]))
	}
	if len(rows) == 0 {
		return
	}
	fp := fpHash(fps)
	if !gaugeDue(ctx, c, "evidence_ladder", fp, cfg.beatEvery) {
		return
	}
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','evidence_ladder',$1)`,
		evlNote(fp, rows))
}

// evlSubjects 族枚举（扫表驱动）——四源并集，序定排防漂移
// （O-71170 增 dcd:okx:tier2=DCD tier2 伞下在持仓，或近 30d exec/凭据
// 在证即入——陈年 exec/迁移基线凭据不续命，族随沉睡自然退场）。
func (c coreService) evlSubjects(ctx context.Context) ([]evlSubj, error) {
	rows, err := c.pool.Query(ctx, `SELECT k, act FROM (
		SELECT 'strat:'||template_ref AS k,
			max(CASE state WHEN 'live' THEN 3 WHEN 'probe' THEN 2 ELSE 1 END) AS act
		FROM fin_strategy WHERE state IN ('live','probe','paper')
		  AND template_ref NOT LIKE 'simdrill%'
		GROUP BY 1
		UNION ALL
		SELECT 'bot:'||venue||':'||inst_id, 3
		FROM fin_bot_order WHERE state='launched' GROUP BY 1,2
		UNION ALL
		SELECT 'earn:'||venue||':'||product, 3
		FROM fin_holding WHERE kind='earn_flexible' GROUP BY 1,2
		UNION ALL
		SELECT 'dcd:okx:tier2',
			CASE WHEN EXISTS(SELECT 1 FROM fin_position p
				JOIN fin_strategy s ON s.id=p.strategy_ref
				WHERE s.template_ref='earn_tier2'
				  AND p.state NOT IN ('closed','orphaned')) THEN 3 ELSE 1 END
		WHERE EXISTS(SELECT 1 FROM fin_position p
			JOIN fin_strategy s ON s.id=p.strategy_ref
			WHERE s.template_ref='earn_tier2'
			  AND p.state NOT IN ('closed','orphaned'))
		   OR EXISTS(SELECT 1 FROM fin_execution e
			JOIN fin_strategy s ON s.id=e.strategy_ref
			WHERE s.template_ref='earn_tier2'
			  AND e.state NOT IN ('failed','rolled_back','rollback_failed')
			  AND (e.state IN ('open','legged')
			       OR e.created_at > now() - interval '30 days'))
		   OR EXISTS(SELECT 1 FROM fin_risk_decision r
			WHERE r.intent->>'op' IN ('dcd_baseline','dcd_settle')
			  AND r.ts > now() - interval '30 days')
	) x ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []evlSubj
	for rows.Next() {
		var s evlSubj
		if err := rows.Scan(&s.key, &s.act); err == nil {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// evlEvidence 单族四维证据装配——按 key 前缀派读面；extra=族自定义
// 机读附注段（O-71170 dcd 族产 dep/wl/dist 等输入契约字段，余族 ""）。
func (c coreService) evlEvidence(ctx context.Context, s evlSubj, cfg evladderCfg,
	regimes map[string]int, now time.Time) (evladder.Input, string, error) {
	var in evladder.Input
	in.Time.WindowDays = cfg.windowDay
	switch {
	case strings.HasPrefix(s.key, "strat:"):
		fam := strings.TrimPrefix(s.key, "strat:")
		in, err := c.evlStratEvidence(ctx, fam, cfg, regimes, now)
		return in, "", err
	case strings.HasPrefix(s.key, "bot:"):
		in, err := c.evlBotEvidence(ctx, s.key, cfg, regimes, now)
		return in, "", err
	case strings.HasPrefix(s.key, "earn:"):
		in, err := c.evlEarnEvidence(ctx, s.key, cfg, regimes, now)
		return in, "", err
	case strings.HasPrefix(s.key, "dcd:"):
		return c.evlDcdTier2Evidence(ctx, s.key, cfg, regimes, now)
	}
	return in, "", fmt.Errorf("未知主体前缀 %q", s.key)
}

// evlActiveMask 活跃日→regime 覆盖掩码+活跃日数（regimes=UTC日→掩码）。
func evlActiveMask(days []string, regimes map[string]int) (int, int) {
	mask, n := 0, 0
	for _, d := range days {
		if m, ok := regimes[d]; ok {
			mask |= m
			n++
		}
	}
	return mask, n
}

// evlNetCost 净期望→Cost 维（NaN 诚实缺——NetPos 只在有样本时有意义）。
func evlNetCost(expect float64) evladder.Cost {
	c := evladder.Cost{NetExpect: expect, CostShare: math.NaN()}
	if !math.IsNaN(expect) {
		c.NetPos = expect > 0
	}
	return c
}

// evlSurvival 首活→今日历天数（t nil=无首活→0）。
func evlSurvival(first *time.Time, now time.Time) int {
	if first == nil {
		return 0
	}
	return int(now.Sub(*first).Hours() / 24)
}
