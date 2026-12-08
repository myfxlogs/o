// ladderexec_book.go —— 规模阶梯 active DB/帧读段（工单O-70510 C2）。
// 输入帧=已发量表机读段直引（evidence_ladder 判级/alloc_shadow 应配/
// alloc_inputs 容量卡——禁重算证据禁第二套枚举）；执行面现状=
// app_config ladder.*/gate.kill.* 批读；riskcap 帽=riskunit.fam
// f_active 反解（riskcap.ResolveRUnit 同源解析序=运行时帽同式）。
// 纯读无写——写径唯一 DMSet 在 beat 段。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"o/internal/portfolio/evladder"
	"o/internal/portfolio/riskcap"
	"o/internal/portfolio/riskunit"
)

// lxFrame 末帧量表读面——id 锚（证据快照锚钉件）+note+ts。
type lxFrame struct {
	id   int64
	note string
	ts   time.Time
}

// lxLastFrame 末帧读面——id+note+ts 三返；无帧→ok=false。
func (c coreService) lxLastFrame(ctx context.Context, ticket string) (lxFrame, bool) {
	var f lxFrame
	if err := c.pool.QueryRow(ctx, `SELECT id, note, ts FROM ops_event
		WHERE event='量表' AND ticket=$1 ORDER BY id DESC LIMIT 1`,
		ticket).Scan(&f.id, &f.note, &f.ts); err != nil {
		return lxFrame{}, false
	}
	return f, true
}

// lxEvlFrame evidence_ladder 末帧→fam→{sug 档序数,lvl 隐含档}。
// 帧缺/段缺→该族不入图（调用侧 sugRank=-1=帧缺段 hold 不虚构）。
func lxEvlFrame(note string) map[string][2]int {
	out := map[string][2]int{}
	for fam, kv := range evlParseSegs(note) {
		sug := evladder.TierRank(kv["sug"])
		lvl, _ := strconv.Atoi(kv["lvl"])
		out[fam] = [2]int{sug, lvl}
	}
	return out
}

// lxShouldMap alloc_shadow 末帧→fam→应配 USD（sh= 段字段——
// NaN/缺段/≤0→不入图=该线豁免）。帧龄判归调用侧。
func lxShouldMap(note string) map[string]float64 {
	out := map[string]float64{}
	for fam, kv := range evlParseSegs(note) {
		if v := ashParseF(kv["sh"]); !math.IsNaN(v) && v > 0 {
			out[fam] = v
		}
	}
	return out
}

// lxAinCards alloc_inputs 末帧→fam→容量卡原料（ashCardSegs 同径——
// cap= 硬线+risk= 反解原料三维一帧取齐）。
func lxAinCards(note string) map[string]ashCard {
	return ashCardSegs(note)
}

// lxCur 执行面现状单族快照。
type lxCur struct {
	st    string
	stt   int64
	cap   float64
	hasSt bool
	hasCp bool
	kill  bool
}

// lxCurStates 执行面现状批读——ladder.st/stt/cap.*.usd+gate.kill.*
// 四前缀一扫（app_config 键域=本拍唯一写面镜像）。
func (c coreService) lxCurStates(ctx context.Context) (map[string]lxCur, error) {
	rows, err := c.pool.Query(ctx, `SELECT key, value#>>'{}' FROM app_config
		WHERE key LIKE 'ladder.st.%' OR key LIKE 'ladder.stt.%'
		   OR key LIKE 'ladder.cap.%' OR key LIKE 'gate.kill.%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*lxCur{}
	get := func(fam string) *lxCur {
		p, ok := out[fam]
		if !ok {
			p = &lxCur{}
			out[fam] = p
		}
		return p
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		switch {
		case strings.HasPrefix(k, "ladder.st."):
			p := get(strings.TrimPrefix(k, "ladder.st."))
			p.st, p.hasSt = v, true
		case strings.HasPrefix(k, "ladder.stt."):
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				get(strings.TrimPrefix(k, "ladder.stt.")).stt = n
			}
		case strings.HasPrefix(k, "ladder.cap.") && strings.HasSuffix(k, ".usd"):
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				p := get(strings.TrimSuffix(strings.TrimPrefix(k, "ladder.cap."), ".usd"))
				p.cap, p.hasCp = f, true
			}
		case strings.HasPrefix(k, "gate.kill."):
			// kill=false 且族无 ladder.* 键=非阶梯族闸（funding_carry
			// 等他域键）——不入图防幽灵族；kill=true 恒入图（retired
			// 闸独立成态——ladder.st 缺席也要被 kill 压制判 retired）。
			fam := strings.TrimPrefix(k, "gate.kill.")
			if v == "true" || v == "\"true\"" {
				get(fam).kill = true
			} else if p, ok := out[fam]; ok {
				p.kill = false // 显式 false=人工解闸复位
			}
		}
	}
	res := make(map[string]lxCur, len(out))
	for fam, p := range out {
		res[fam] = *p
	}
	return res, rows.Err()
}

// lxGetF 配置读缝——cfg 快照优先，nil/缺键→pool 直读兜底
// （riskcap.poolGetF 同型——本拍键全为机器写面热值须读新）。
func (c coreService) lxGetF(ctx context.Context, key string) (float64, error) {
	if c.cfg != nil {
		if v, err := c.cfg.GetFloat(key); err == nil {
			return v, nil
		}
	}
	var v float64
	err := c.pool.QueryRow(ctx,
		`SELECT (value#>>'{}')::float8 FROM app_config WHERE key=$1`, key).Scan(&v)
	return v, err
}

// lxRiskcapUSD riskcap 帽反解 USD——n_cap=floor(Units(NAV,f,rUnit))
// ×uNot（riskcap.Eval capN 同式）；f_active 键缺/≤0→豁免（no_f_active
// 同律 fail-open——帽缺席不编值）；rUnit/uNot=riskcap.ResolveRUnit
// 直解（运行时帽同解析序——fam_key/inst_key 同源）。
// 仅 strat: 族有 tmpl 语义——bot/earn 无 riskunit.fam 键域→豁免。
func (c coreService) lxRiskcapUSD(ctx context.Context, fam string, nav float64) (float64, bool) {
	if !strings.HasPrefix(fam, "strat:") || nav <= 0 || math.IsNaN(nav) {
		return 0, false
	}
	tmpl := strings.TrimPrefix(fam, "strat:")
	f, err := c.lxGetF(ctx, "riskunit.fam."+tmpl+".f_active")
	if err != nil || f <= 0 {
		return 0, false
	}
	getF := func(k string) (float64, error) { return c.lxGetF(ctx, k) }
	rUnit, uNot, _ := riskcap.ResolveRUnit(getF, tmpl, "", 0, 0)
	if rUnit <= 0 || math.IsNaN(rUnit) {
		return 0, false
	}
	if uNot <= 0 || math.IsNaN(uNot) {
		uNot = rUnit // riskcap 同律——单位名义未解按 1R 计保守向
	}
	nCap := math.Floor(riskunit.Units(nav, f, rUnit))
	if nCap < 0 {
		nCap = 0
	}
	return nCap * uNot, true
}

// lxBoundsOf 单族三线上界装配——should=alloc_shadow 应配、alloc=
// alloc_inputs cap= 硬线（q=ok 才算）、risk=riskcap 帽；fresh 标
// 由调用侧按帧龄统一判（陈帧对应线豁免不编值）。
func (c coreService) lxBoundsOf(ctx context.Context, fam string,
	should map[string]float64, shouldFresh bool,
	cards map[string]ashCard, cardsFresh bool, nav float64) lxBounds {
	var b lxBounds
	if shouldFresh {
		if v, ok := should[fam]; ok {
			b.ShouldUSD, b.ShouldOK = v, true
		}
	}
	if cardsFresh {
		if card, ok := cards[fam]; ok && card.capQ == "ok" &&
			!math.IsNaN(card.capUSD) {
			b.AllocCapUSD, b.AllocOK = card.capUSD, true
		}
	}
	if usd, ok := c.lxRiskcapUSD(ctx, fam, nav); ok {
		b.RiskcapUSD, b.RiskOK = usd, true
	}
	return b
}

// lxCfg C2 执行面阈值——全 config 键（c2.*/exec/risk 复用键），
// 缺省=钦定初值（app_config 热调免重启）。
type lxCfg struct {
	active      bool
	beatEvery   time.Duration
	evlStale    time.Duration // evidence_ladder 帧龄界——超龄=证据陈不判
	allocStale  time.Duration // alloc_shadow/inputs 帧龄界——超龄=该线豁免
	probeUSD    float64       // probe 档帽=min(exec.probe_notional_usd, risk.max_notional_usd)
	cooldown    time.Duration // c2.cooldown_hours——降档冷却窗
	retireAfter time.Duration // c2.retire_days——dormant 滞留退役窗
	shadowDays  int           // c2.shadow_days——对照窗
	minFrames   int           // c2.min_frames——对照窗最少帧数
}

func (c coreService) lxCfgLoad(ctx context.Context) lxCfg {
	i := func(k string, def int64) int64 {
		if v, err := c.lxGetF(ctx, k); err == nil {
			return int64(v)
		}
		return def
	}
	// probe 档帽=现行 opener 双帽取小同式（probe_notional∧
	// max_notional——两键皆读成才取小，缺一=该键值，双缺=0
	// fail-closed 与 opener 同律）。
	probeUSD := 0.0
	{
		p1, e1 := c.lxGetF(ctx, "exec.probe_notional_usd")
		p2, e2 := c.lxGetF(ctx, "risk.max_notional_usd")
		switch {
		case e1 == nil && e2 == nil:
			probeUSD = math.Min(p1, p2)
		case e1 == nil:
			probeUSD = p1
		case e2 == nil:
			probeUSD = p2
		}
	}
	active := false
	if c.cfg != nil {
		if v, err := c.cfg.GetBool("c2.active"); err == nil {
			active = v
		}
	}
	return lxCfg{
		active:      active,
		beatEvery:   time.Duration(i("c2.beat_hours", 2)) * time.Hour,
		evlStale:    time.Duration(i("c2.frame_stale_hours", 30)) * time.Hour,
		allocStale:  time.Duration(i("c2.alloc_stale_hours", 30)) * time.Hour,
		probeUSD:    probeUSD,
		cooldown:    time.Duration(i("c2.cooldown_hours", 24)) * time.Hour,
		retireAfter: time.Duration(i("c2.retire_days", 30)) * 24 * time.Hour,
		shadowDays:  int(i("c2.shadow_days", 7)),
		minFrames:   int(i("c2.min_frames", 48)),
	}
}

// lxAllocFresh 帧龄判定——alloc_shadow/alloc_inputs 共用 stale 界
// （缺帧/超龄=false——陈帧不作数但不让位整拍）。
func lxAllocFresh(ts time.Time, ok bool, stale time.Duration, now time.Time) bool {
	return ok && now.Sub(ts) <= stale
}

// lxDMSet 写径唯一入口包装——DMSet 三列账行（key/旧/新/证据）由
// config.Client 产；evidence 必携阶梯帧锚（spec 禁线钉件）。
func (c coreService) lxDMSet(ctx context.Context, key string,
	value any, evidence string) error {
	if c.cfg == nil {
		return fmt.Errorf("cfg 缺席——DM 写径不可用")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = c.cfg.DMSet(ctx, key, raw, evidence, "O-70510")
	return err
}
