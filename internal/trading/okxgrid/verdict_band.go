// verdict_band.go —— 破带判官（工单O-62131：跌破/涨破区间存货处置闸）。
// 从 verdict.go 棘轮拆出（O-46378 先例同径——判官第四态 vBandStop
// 全谱在此件：纯判定 judgeBand + 取数径 judgeBandLive）。
package okxgrid

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
)

// judgeBand 破带纯判定（零 IO 可测——工单O-62131）：现价=venue ticker
// 实时（Details.RunPx 出带后实证冻结不可用），d1Streak=近 N 根已确认
// 1D 收盘连续界外根数（未确认在飞 bar 不计——首 bar 不误停），
// baseFrac=基币市值/(基币+计价币)最新快照占估值。
// 三要件全满→vBandStop（stopType 恒 "1" 回收形卖存货——与亏损判平
// 的 kill_stop_type 可配不同：破带语义=出售存货回 quote 钉死）。
func (c verdictCfg) judgeBand(ageH, curPx, minPx, maxPx float64, d1Streak int, s snapRow) (verdictKind, string) {
	if !c.bandEnabled || c.bandDepth <= 0 || c.bandConfirms <= 0 {
		return vHold, ""
	}
	if ageH < c.stopWarmupH || minPx <= 0 || maxPx <= minPx || curPx <= 0 {
		return vHold, "" // 热身/判据缺=fail-closed 不虚构
	}
	var bound float64
	var dir, edge string
	switch {
	case curPx < minPx*(1-c.bandDepth):
		bound, dir, edge = minPx*(1-c.bandDepth), "下破", "下界"
	case curPx > maxPx*(1+c.bandDepth):
		bound, dir, edge = maxPx*(1+c.bandDepth), "上破", "上界"
	default:
		return vHold, "" // 现价在界内或界外深度未达——不判
	}
	if d1Streak < c.bandConfirms {
		return vHold, "" // 确认窗未满（含在飞未确认 bar 不计）
	}
	baseVal := s.baseSz * curPx
	frac := 0.0
	if baseVal+s.quoteSz > 0 {
		frac = baseVal / (baseVal + s.quoteSz)
	}
	if frac < c.bandBaseFrac {
		return vHold, "" // 现货无存货零动作（票面验收④）
	}
	return vBandStop, fmt.Sprintf("破带%s:现价 %.4f 越%s %.4f(深度>%.1f%%) 连续%d根已确认D1收界外+基币库存占估值 %.0f%%≥%.0f%%",
		dir, curPx, edge, bound, c.bandDepth*100,
		c.bandConfirms, frac*100, c.bandBaseFrac*100)
}

// cand 在飞 bot 判官候选行（verdictBots 扫描产物——judgeBandLive
// 取数径同吃此型）。
type cand struct {
	id, sid    int64
	venue      string
	algo, inst string
	params     json.RawMessage
	ageH       float64
	s          snapRow
	// O-70510 C2 阶梯收编面——tier=阶梯 sug 档序数（-1=无证据
	// fail-closed）、kill=gate.kill.bot 族闸、cap/capOK=族级仓位
	// 帽余量判据原料。
	ladderTier  int
	ladderKill  bool
	ladderCap   float64
	ladderCapOK bool
}

// judgeBandLive 破带判官取数径（O-62131）：现价=ticker 实时、
// d1Streak=已确认 1D 收盘连续界外根数、带=minPx/maxPx 出 bot params。
// 任一输入败→vHold 让位（破带判不阻常判——败情只缩判据不放大）。
// pxCache/closesCache=拍内同 inst 共享（多平行 bot 同价同 K 线）。
func (r *Runner) judgeBandLive(ctx context.Context, vc verdictCfg, c cand,
	pxCache map[string]float64, closesCache map[string][]float64) (verdictKind, string) {
	var p struct {
		MaxPx, MinPx float64
	}
	if err := json.Unmarshal(c.params, &p); err != nil || p.MaxPx <= p.MinPx {
		return vHold, ""
	}
	px, ok := pxCache[c.inst]
	if !ok {
		v, err := r.ad.TickerLast(ctx, c.inst)
		if err != nil || v <= 0 {
			log.Printf("[okxgrid] bot#%d %s ticker 现价读败（破带判让位）: %v", c.id, c.inst, err)
			return vHold, ""
		}
		px = v
		pxCache[c.inst] = px
	}
	// 确认窗=近 bandConfirms+2 根已确认 1D 收盘——md_klines.confirm
	// 布尔列=收线终态（在飞 bar confirm=false 不入判——验收⑤）。
	closes, ok := closesCache[c.inst]
	if !ok {
		rows, err := r.pool.Query(ctx,
			`SELECT c FROM md_klines WHERE venue='okx' AND inst_id=$1 AND bar='1D'
			 AND confirm ORDER BY ts DESC LIMIT $2`,
			c.inst, vc.bandConfirms+2)
		if err != nil {
			log.Printf("[okxgrid] bot#%d %s D1收盘读败（破带判让位）: %v", c.id, c.inst, err)
			return vHold, ""
		}
		for rows.Next() {
			var cl float64
			if err := rows.Scan(&cl); err != nil {
				rows.Close()
				return vHold, ""
			}
			closes = append(closes, cl)
		}
		rows.Close()
		closesCache[c.inst] = closes
	}
	// streak=自最新确认收盘起连续界外（深度界=同 judgeBand 口径——
	// 确认侧用同一 depth 阈：界外浅幅不算破带延续）。
	lo, hi := p.MinPx*(1-vc.bandDepth), p.MaxPx*(1+vc.bandDepth)
	streak := 0
	for _, cl := range closes {
		if streak >= vc.bandConfirms {
			break
		}
		if cl < lo || cl > hi {
			streak++
		} else {
			break // 一根收回界内=连续断——streak 止于此
		}
	}
	return vc.judgeBand(c.ageH, px, p.MinPx, p.MaxPx, streak, c.s)
}
