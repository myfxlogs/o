// allocshadow_beat.go —— shadow 组合分配器慢拍（工单O-60750 波次二
// D2——「组合层资本应如何分配」建议帧首跑）。
//
//	输入=已发帧机读段（alloc_inputs 六维卡+evidence_ladder 判级——
//	D1/C1 契约即接口，禁重读证据源禁第二套枚举禁 NAV 重造）；
//	实配=台账直读（strat notional/bot 末快照/earn holding——轻量
//	三查）。应配=allocshadow.Suggest 五级约束链（证据→cap→risk→
//	clu→ven 每级只压不抬）。
//	输出=量表帧 ticket='alloc_shadow'（应配vs实配差分+超欠配榜+
//	输入快照），gaugeDue 同纹抑闸（实配变=纹变自报）。
//	冻结/解冻机械落帧；帧缺/超龄/NAV 缺→insuff 词表如实标仍照落
//	（机械落帧纪律——全缺亦出 insuff 帧不缺席）。
//	纯 shadow 禁线：零执行零 sizing 零配置写——消费归裁定链。
package main

import (
	"context"
	"math"
	"sort"
	"strconv"
	"time"

	"o/internal/portfolio/allocshadow"
)

// ashCfg 分配器阈值面——全 config 键（allocator.*），缺省=
// canonical 初值（app_config 可热调免重启）。
type ashCfg struct {
	beatEvery time.Duration
	stale     time.Duration
	w         [5]float64
	maxRisk   float64
	cluMax    float64
}

func (c coreService) ashCfgLoad() ashCfg {
	f := func(k string, def float64) float64 {
		if c.cfg != nil {
			if v, err := c.cfg.GetFloat("allocator." + k); err == nil {
				return v
			}
		}
		return def
	}
	i := func(k string, def int64) int {
		if c.cfg != nil {
			if v, err := c.cfg.GetInt("allocator." + k); err == nil {
				return int(v)
			}
		}
		return int(def)
	}
	return ashCfg{
		beatEvery: time.Duration(i("beat_hours", 20)) * time.Hour,
		stale:     time.Duration(i("frame_stale_hours", 30)) * time.Hour,
		w: [5]float64{
			f("weight.l0", 0), f("weight.l1", 0.02), f("weight.l2", 0.06),
			f("weight.l3", 0.15), f("weight.l4", 0.25),
		},
		maxRisk: f("max_risk_frac", 0.05),
		cluMax:  f("cluster_max_pct", 0.40),
	}
}

// allocShadowBeat shadow 分配拍——帧消费→五级链→差分榜量表落账。
func (c coreService) allocShadowBeat(ctx context.Context) {
	cfg := c.ashCfgLoad()
	rcp := c.rcpCfgLoad()
	now := time.Now().UTC()
	insuff := map[string]bool{}

	// 输入帧——缺/超龄如实标（照常算照常落：机械落帧纪律）。
	cardNote, cardTs, cardOK := c.ashLastFrame(ctx, "alloc_inputs")
	evlNote, evlTs, evlOK := c.ashLastFrame(ctx, "evidence_ladder")
	if !cardOK {
		insuff["card_frame"] = true
	}
	if !evlOK {
		insuff["evl_frame"] = true
	}
	if cardOK && now.Sub(cardTs) > cfg.stale || evlOK && now.Sub(evlTs) > cfg.stale {
		insuff["inputs_stale"] = true
	}
	cards := map[string]ashCard{}
	if cardOK {
		cards = ashCardSegs(cardNote)
	}
	lvls := map[string]int{}
	if evlOK {
		for fam, kv := range evlParseSegs(evlNote) {
			lvls[fam], _ = strconv.Atoi(kv["lvl"])
		}
	}

	// NAV——缺/≤0→全族 sh=0 仍落帧（insuff=nav 如实标不虚构分配）。
	navUSD, navOK, _ := c.rcpNAV(ctx)
	if !navOK || navUSD <= 0 || math.IsNaN(navUSD) {
		insuff["nav"] = true
		navOK = false
	}

	subs, err := c.evlSubjects(ctx) // 同口径枚举——禁第二套（D1 同径）
	if err != nil {
		insuff["enum"] = true
	}
	var fams []allocshadow.Fam
	var rows []ashRow
	for _, s := range subs {
		lvl, hasLvl := lvls[s.key]
		if !hasLvl {
			lvl = -1 // 帧缺段=无证据（w=0 不给应配——lvl_miss 注 insuff）
			insuff["lvl_miss"] = true
		}
		card, cOK := cards[s.key]
		f := allocshadow.Fam{Key: s.key, Level: lvl}
		if cOK {
			if card.riskQ == "ok" {
				f.RUnitUSD, f.UNotUSD = card.runit, card.unot
			}
			if card.capQ == "ok" {
				f.CapUSD = card.capUSD
			}
			f.Cluster = card.cluster
		} else {
			insuff["card_miss"] = true
		}
		f.Venues = c.ashVenues(ctx, s.key)
		if len(f.Venues) == 0 {
			insuff["ven_miss"] = true
		}
		act, aerr := c.ashActual(ctx, s.key, rcp.tax.Stable)
		if aerr != nil {
			act = math.NaN()
		}
		fams = append(fams, f)
		rows = append(rows, ashRow{tier: s.act, lvl: lvl, act: act,
			venues: f.Venues, cluster: f.Cluster})
	}
	outs := allocshadow.Suggest(fams, navUSD, allocshadow.Params{
		W: cfg.w, MaxRiskFrac: cfg.maxRisk,
		ClusterMax: cfg.cluMax, VenueMax: rcp.caps.VenueMaxPct,
	})
	var fps []string
	diffs := map[string]float64{}
	byKey := map[string]int{}
	for i := range rows {
		rows[i].out = outs[i] // Suggest 保序——行序=输入序同位回填
		if !math.IsNaN(rows[i].act) {
			rows[i].diff = rows[i].out.ShouldUSD - rows[i].act
		}
		diffs[rows[i].out.Key] = rows[i].diff
		byKey[rows[i].out.Key] = i
		fps = append(fps, ashFPPart(rows[i]))
	}
	// 榜排——allocshadow.Rank 同径（|d| 降序+NaN 尾禁第二排名径；
	// 指纹先取=榜序不入纹，榜序机械派生不属现实面）。
	ranked := allocshadow.Rank(outs, diffs)
	rows2 := make([]ashRow, 0, len(rows))
	for _, o := range ranked {
		rows2 = append(rows2, rows[byKey[o.Key]])
	}
	rows = rows2
	ins := make([]string, 0, len(insuff))
	for k := range insuff {
		ins = append(ins, k)
	}
	sort.Strings(ins)
	fp := fpHash(append(fps, ins...))
	if !gaugeDue(ctx, c, "alloc_shadow", fp, cfg.beatEvery) {
		return
	}
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','alloc_shadow',$1)`,
		ashNote(fp, navUSD, rows, ins))
}
