// mktstruct_scan.go —— 市场结构探针扫描面（O-60730）：棒史窗/增量扫/
// tick 滑窗/三类判据/fp 幂等升件——主件契约见 mktstruct.go 包注。
package mktstruct

import (
	"context"
	"fmt"
	"sort"
	"time"

	"o/internal/platform/escpost"
)

// refreshHolds 在册持仓/网格品种（fin_position 未闭+fin_bot_order launched）。
func (d *Detector) refreshHolds(ctx context.Context) error {
	rows, err := d.pool.Query(ctx, `SELECT inst_id FROM fin_position WHERE state<>'closed'
		UNION SELECT inst_id FROM fin_bot_order WHERE state='launched'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	holds := map[string]bool{}
	for rows.Next() {
		var inst string
		if err := rows.Scan(&inst); err != nil {
			return err
		}
		holds[inst] = true
	}
	d.holds = holds
	return rows.Err()
}

// refreshBars 棒史窗重建——45d 确认棒窗（≥21 棒/inst 足前窗+本体）按 inst
// 分桶新→旧截 21。水印 lastTs 不清零（增量扫语义跨刷新生效——重启 seed
// =最新棒−1，fp 对账兜底同窗零重复帧）。
func (d *Detector) refreshBars(ctx context.Context) error {
	rows, err := d.pool.Query(ctx, `SELECT inst_id,ts,o,h,l,c,vol_ccy FROM md_klines
		WHERE venue='okx' AND bar='1D' AND confirm AND ts>now()-interval '45 days'
		ORDER BY inst_id,ts DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	fresh := map[string][]bar{}
	for rows.Next() {
		var inst string
		var b bar
		if err := rows.Scan(&inst, &b.ts, &b.o, &b.h, &b.l, &b.c, &b.volCcy); err != nil {
			return err
		}
		if len(fresh[inst]) < breakWindow+1 {
			fresh[inst] = append(fresh[inst], b)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for inst, bs := range fresh {
		w := d.wins[inst]
		if w == nil {
			w = &instWin{}
			d.wins[inst] = w
		}
		// 已有增量棒合并（新棒可能已超前 stats 拉取的窗）——按 ts 去重归并。
		seen := map[time.Time]bool{}
		merged := append([]bar{}, bs...)
		for _, b := range bs {
			seen[b.ts] = true
		}
		for _, ob := range w.bars {
			if !seen[ob.ts] {
				merged = append(merged, ob)
			}
		}
		sort.Slice(merged, func(i, j int) bool { return merged[i].ts.After(merged[j].ts) })
		if len(merged) > breakWindow+1 {
			merged = merged[:breakWindow+1]
		}
		w.bars = merged
	}
	return d.scanNewBars(ctx)
}

// scanNewBars 增量棒扫——covered 品种新确认棒逐根过三类 klines 判据。
// 水印=lastTs（重启 seed 空→stats 窗内最新棒−1 起评，fp 对账防重）。
func (d *Detector) scanNewBars(ctx context.Context) error {
	for inst, w := range d.wins {
		if d.covered(inst) == tierTail {
			continue
		}
		// 新→旧反转成旧→新逐根评（前窗=比它旧的棒）。
		for i := len(w.bars) - 1; i >= 0; i-- {
			b := w.bars[i]
			if !b.ts.After(w.lastTs) {
				continue
			}
			if i+1 >= len(w.bars) { // 窗内最旧棒无前窗——留史不评
				w.lastTs = b.ts
				continue
			}
			prior := w.bars[i+1:]
			if len(prior) > breakWindow {
				prior = prior[:breakWindow]
			}
			d.klineLegs(ctx, inst, b, prior)
			w.lastTs = b.ts
		}
	}
	return nil
}

// klineLegs 单棒三类 klines 判据（range_break/vol_spike 两腿同棒可双发——
// 不同 kind 语义独立）。
func (d *Detector) klineLegs(ctx context.Context, inst string, b bar, prior []bar) {
	if len(prior) < minPriorBars {
		return
	}
	if d.now().Sub(b.ts) > barMaxAge {
		return // 陈棒不出新事件——禁陈旧 bar 冒充新鲜事件
	}
	hi, lo, prevC := prior[0].h, prior[0].l, prior[0].c
	vols := make([]float64, 0, len(prior))
	for _, p := range prior {
		if p.h > hi {
			hi = p.h
		}
		if p.l < lo {
			lo = p.l
		}
		vols = append(vols, p.volCcy)
	}
	medV := median(vols)
	if medV <= 0 || prevC <= 0 {
		return
	}
	volx := b.volCcy / medV
	chg := (b.c - prevC) / prevC
	sev := int(volx / breakVolMult)
	if sev < 1 {
		sev = 1
	}
	dir, bound, width := "", 0.0, 0.0
	if b.c > hi {
		dir, bound, width = "up", hi, (b.c-hi)/hi
	} else if b.c < lo {
		dir, bound, width = "down", lo, (lo-b.c)/lo
	}
	if dir != "" && volx >= breakVolMult {
		d.fire(ctx, inst, "range_break", dir, b.ts.Format("20060102"), sev,
			fmt.Sprintf("range_break inst=%s dir=%s close=%g bound=%g width=%.2f%% chg=%.2f%% volx=%.1f med20v=%g",
				inst, dir, b.c, bound, width*100, chg*100, volx, medV))
	}
	if volx >= volMult && abs(chg) >= volChgPct {
		sev2 := int(volx / volMult)
		if sev2 < 1 {
			sev2 = 1
		}
		d.fire(ctx, inst, "vol_spike", sign(chg), b.ts.Format("20060102"), sev2,
			fmt.Sprintf("vol_spike inst=%s dir=%s chg=%.2f%% volx=%.1f med20v=%g vol=%g",
				inst, sign(chg), chg*100, volx, medV, b.volCcy))
	}
}

// rapidLeg tick 窗急速崩涨腿——ref=窗口最老合格样本（1h 腿窗龄∈[55m,65m]，
// 4h 腿∈[235m,245m]），样本不足=静默（冷启窗未满不产假阳性）。
func (d *Detector) rapidLeg(ctx context.Context, inst string, w *instWin) {
	if len(w.ring) < 2 {
		return
	}
	now := d.now()
	last := w.ring[len(w.ring)-1]
	leg := func(ageMin, thr float64) (ref tickSample, mv float64, hit bool) {
		for _, s := range w.ring {
			a := now.Sub(s.ts).Minutes()
			if a >= ageMin-5 && a <= ageMin+5 {
				ref = s
				break // 旧→新序首个合格=窗内最老
			}
		}
		if ref.ts.IsZero() || ref.px <= 0 {
			return ref, 0, false
		}
		mv = last.px/ref.px - 1
		return ref, mv, abs(mv) >= thr
	}
	for _, l := range []struct {
		age float64
		thr float64
		nam string
	}{{60, rapid1h, "1h"}, {240, rapid4h, "4h"}} {
		ref, mv, hit := leg(l.age, l.thr)
		if !hit {
			continue
		}
		sev := int(abs(mv) / l.thr)
		anchor := now.UTC().Format("20060102T15") + "h" + l.nam
		d.fire(ctx, inst, "rapid_move", sign(mv), anchor, sev,
			fmt.Sprintf("rapid_move inst=%s dir=%s win=%s move=%.2f%% ref_px=%g last=%g ref_ts=%s",
				inst, sign(mv), l.nam, mv*100, ref.px, last.px, ref.ts.UTC().Format("15:04")))
	}
}

// fire fp 纹幂等落件——快径册→DB 对账→分级落账（O-60830 火力纪律）：
// 结构件恒升件；rapid_move 仅崩盘级（持仓面保灵敏/余 sev≥2 双阈）；
// 同 inst|kind 4h 冷却窗内续帧降观测档（event='观测'不入待决）。
// O-69200 件③：非持仓面 market_structure 事件不再逐条升件——入
// digest 缓冲由 Check 尾冲刷类级单升（esc_scope='*' 聚合档，note
// 携 member fps 串）；持仓面 market_structure_pos 恒逐事件不聚合。
func (d *Detector) fire(ctx context.Context, inst, kind, dir, anchor string, sev int, body string) {
	fp := fmt.Sprintf("mkt:okx:%s:%s:%s:s%d", inst, kind, anchor, sev)
	if d.fired[fp] {
		return
	}
	pos := d.holds[inst]
	class := "market_structure"
	if pos {
		class = "market_structure_pos"
	}
	var n int
	// fp 对账双档——per-inst 升件行（scope=inst）+digest 聚合行
	// （scope='*'，member fps 在 note 串内）；fp 自带 inst 语义，
	// 跨 scope 命中即同事件已报（聚合行计已报——不重入缓冲）。
	if err := d.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_class=$1 AND esc_scope = ANY($2::text[]) AND note LIKE '%'||$3||'%'`,
		class, []string{inst, "*"}, fp).Scan(&n); err != nil || n > 0 {
		return // 读败=不落防刷屏（fp 对账 fail-closed）；在案=幂等
	}
	esc := kind != "rapid_move" || pos || sev >= 2 // O-60830 分级判据
	ck := inst + "|" + kind
	if esc && d.now().Sub(d.lastEsc[ck]) < escCooldown {
		esc = false // 冷却窗内续帧不新升——降观测档如实记
	}
	note := fmt.Sprintf("mkts %s tier=%s %s anchor=%s sev=s%d fp=%s",
		kind, tierName(d.covered(inst)), body, anchor, sev, fp)
	if esc && !pos {
		// 聚合径——入缓冲待 flushDigest 类级单升；lastEsc 缓冲时点
		// 起算（事件已在升件轨，不再另计）。
		d.digest = append(d.digest, digestEntry{
			inst: inst, kind: kind, dir: dir, anchor: anchor, sev: sev, fp: fp})
		d.lastEsc[ck] = d.now()
		d.fired[fp] = true
		return
	}
	var err error
	if esc {
		_, err = escpost.Insert(ctx, d.pool, class, inst, note, 0)
		if err == nil {
			d.lastEsc[ck] = d.now()
		}
	} else {
		_, err = escpost.Observe(ctx, d.pool, class, inst, note)
	}
	if err == nil {
		d.fired[fp] = true
	}
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	ys := append([]float64{}, xs...)
	sort.Float64s(ys)
	if len(ys)%2 == 1 {
		return ys[len(ys)/2]
	}
	return (ys[len(ys)/2-1] + ys[len(ys)/2]) / 2
}
func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
func sign(x float64) string {
	if x < 0 {
		return "down"
	}
	if x > 0 {
		return "up"
	}
	return "flat"
}
func tierName(t tier) string {
	switch t {
	case tierMajor:
		return "A"
	case tierMid:
		return "B"
	default:
		return "C"
	}
}
