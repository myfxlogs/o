// verdict.go —— bot 判决环（业主令 2026-11-21 全域自判授权：
// 所有策略/订单的开平加减全归 O 自判，判据 O 自定禁给建议值；
// 唯一业主判据=全项目年总收益>8% 实证，证实前不得请款增资）。
//
// 每拍（snapSync 后）对在飞 bot 读 fin_bot_equity_snap 快照账下三判：
//
//	平:age≥warmup 且 total_pnl≤-stop_frac×investment 于 patience 窗内
//	   快照全亏穿 → venue Stop(钦定回收形 stopType)+state迁+判例行
//	破带:现价界外深度>band_depth 且近 band_d1_confirms 根已确认 D1
//	   收盘全在界外 且基币库存占估值≥band_base_frac → Stop(stopType=1
//	   回收卖存货——工单O-62131：跌破/涨破区间后网格收益失源、BTC
//	   delta 裸露，-15%总亏线判不出死存货；现价=venue ticker 实时,
//	   Details.RunPx 实证出带后冻结不可用作判据价)
//	加:age≥min_age 且网格 APR≥scale_apr_min 且 float≥-float_frac×investment
//	   且聚合投入+scale_sz≤agg_cap 且同 inst 平行数<max_parallel
//	   → 平行 bot 再拉（克隆参数换 quoteSz）
//	收:grid_profit≥harvest_min 且距上次收割≥cooldown → WithdrawIncome
//
// 判据全 dm 域（机器自调——业主令钦「判据 O 自行判断」）；agg_cap 是
// 线内机器护栏非业主键（红线=本金总额一条业主线，线内归 system 域自裁）。
// 幂等:state 迁移防重停、平行计数防重开、收割阈+cooldown 防重收；
// 手动单(source=manual-owner-order)同入判域——业主令授权不分出处。
package okxgrid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"
)

// snapRow 快照行（判官读面+skew 观察面）。
type snapRow struct {
	invest, gridP, floatP, totalP float64
	baseSz, quoteSz, runPx        float64 // skew 度量面（baseSz=curBaseSz×runPx——O-54607）；quoteSz=curQuoteSz（破带存货占比分母腿——O-62131）
}

// verdictKind 判词三态。
type verdictKind int

const (
	vHold verdictKind = iota
	vStop
	vScale
	vBandStop
)

// judge 纯判定（零 IO 可测）：ageH=单龄小时，bad=窗内亏穿快照数,all=窗内快照总数。
func (c verdictCfg) judge(ageH float64, s snapRow, bad, all int) (verdictKind, string) {
	if ageH >= c.stopWarmupH && all >= 3 && bad == all &&
		s.totalP <= -c.stopFrac*s.invest && s.invest > 0 {
		return vStop, fmt.Sprintf("总收益 %.2f 亏穿 -%.0f%%×投额 %.0f 持续窗全穿(%d/%d快照)", s.totalP, c.stopFrac*100, s.invest, bad, all)
	}
	if s.invest > 0 && ageH >= c.scaleMinAgeH {
		apr := s.gridP / s.invest / ageH * 24 * 365
		if apr >= c.scaleAprMin && s.floatP >= -c.scaleFloatMax*s.invest {
			return vScale, fmt.Sprintf("网格 APR %.1f%%≥%.0f%% 且浮亏 %.2f 在界——产能实证可加", apr*100, c.scaleAprMin*100, s.floatP)
		}
	}
	return vHold, ""
}

// verdictBots 判决拍——snapSync 后对在飞 bot 逐台下判。
func (r *Runner) verdictBots(ctx context.Context) error {
	vc := r.verdictCfg(ctx)
	if !vc.enabled {
		return nil
	}
	kill, _ := r.cfg.GetBool("gate.kill.okx_grid")
	sw, _ := r.cfg.GetBool("okxgrid.live_switch")
	rows, err := r.pool.Query(ctx,
		`SELECT b.id,b.algo_id,b.inst_id,b.venue,b.params,COALESCE(b.strategy_id,0),
		        EXTRACT(EPOCH FROM (now()-b.launched_at))/3600.0,
		        s.investment,s.grid_profit,s.float_profit,s.total_pnl,s.cb,s.rp,s.cq
		 FROM fin_bot_order b JOIN LATERAL (
		   SELECT investment,grid_profit,float_profit,total_pnl,
		          COALESCE(NULLIF(details->>'curBaseSz','')::numeric,0) cb,
		          COALESCE(NULLIF(details->>'runPx','')::numeric,0) rp,
		          COALESCE(NULLIF(details->>'curQuoteSz','')::numeric,0) cq
		   FROM fin_bot_equity_snap e WHERE e.bot_id=b.id ORDER BY ts DESC LIMIT 1
		 ) s ON true WHERE b.state='launched'`)
	if err != nil {
		return err
	}
	var cs []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.algo, &c.inst, &c.venue, &c.params, &c.sid, &c.ageH,
			&c.s.invest, &c.s.gridP, &c.s.floatP, &c.s.totalP, &c.s.baseSz, &c.s.runPx, &c.s.quoteSz); err != nil {
			rows.Close()
			return err
		}
		cs = append(cs, c)
	}
	rows.Close()
	var agg float64
	instInv := map[string]float64{} // O-70510：inst 级实配合计（ladder.cap 余量判原料）
	for _, c := range cs {
		agg += c.s.invest
		instInv[c.venue+"|"+c.inst] += c.s.invest
	}
	// O-70510 C2 阶梯收编输入——档=tier（evidence_ladder 帧 sug，
	// 帧缺/超龄/族缺段=-1 fail-closed 判加永不放大）；闸/帽=
	// app_config gate.kill.bot.*/ladder.cap.bot.*.usd 直读（配置
	// 即真源——retired 族停开仓+判加帽余量判据）。闸读败=整拍
	// 让位下拍重试（同其余读面败径——kill/cap 不可知不臆判）。
	tiers, _ := r.lxTiers(ctx)
	gates, gerr := r.lxBotGates(ctx)
	if gerr != nil {
		return fmt.Errorf("ladder 闸读败（判决拍让位下拍）: %w", gerr)
	}
	// 破带判官输入缓存（O-62131）：现价=ticker 实时（venue 真值——
	// Details.RunPx 出带后实证冻结不可用）、d1Streak=已确认 1D 收盘
	// 连续界外根数（在飞未确认 bar 不计）。同 inst 多 bot 共享一价/
	// 一带判定面——但带各异（params 自带），streak 按 inst+带判。
	pxCache := map[string]float64{}
	closesCache := map[string][]float64{}
	for _, c := range cs {
		var bad, all int
		if err := r.pool.QueryRow(ctx,
			`SELECT count(*) FILTER (WHERE total_pnl <= $2), count(*)
			 FROM fin_bot_equity_snap WHERE bot_id=$1 AND ts>now()-make_interval(hours=>$3)`,
			c.id, -vc.stopFrac*c.s.invest, vc.stopPatienceH).Scan(&bad, &all); err != nil {
			log.Printf("[okxgrid] bot#%d 窗快照读败（判官让位下拍）: %v", c.id, err)
			continue
		}
		r.skewObserve(ctx, c.id, c.algo, c.inst, c.s) // O-54607：库存 skew observe 影子档——度量+假想动作记账，零判决行为变更（置 switch 前——判词 continue 不跳过观察）
		// O-70510：阶梯输入落候选（tier 缺席=-1 fail-closed；闸/帽
		// 族键=bot:<venue>:<inst> evlSubjects 枚举行同词表）。
		fam := lxFamOf(c.venue, c.inst)
		if t, ok := tiers[fam]; ok {
			c.ladderTier = t
		} else {
			c.ladderTier = -1
		}
		if g, ok := gates[fam]; ok {
			c.ladderKill, c.ladderCap, c.ladderCapOK = g.kill, g.capUSD, g.hasCap
		}
		k, why := vc.judge(c.ageH, c.s, bad, all)
		// 破带判（O-62131）：三要件全满→vBandStop 压过常判（破带语义
		// =死存货回收，stopType 恒 "1" 不走 kill_stop_type 可配）。
		// 输入败（ticker/klines/params 读败）→ 破带让位本拍不误伤常判。
		if vc.bandEnabled {
			if bk, bwhy := r.judgeBandLive(ctx, vc, c, pxCache, closesCache); bk == vBandStop {
				k, why = bk, bwhy
			}
		}
		// O-70510：gate.kill.bot 族闸=阶梯 retired 档停开仓——压过
		// 常判/判加（存量 bot=族级部署资本，退役=回收）；破带/亏损
		// 判平已是停不重复覆盖（判词优先级：安全件>阶梯闸）。
		var ladderStop bool
		if k, ladderStop = lxKillOverride(k, c.ladderKill); ladderStop {
			why = fmt.Sprintf("ladder gate.kill.%s=true（retired 档）——阶梯退役停开仓回收", fam)
		}
		switch k {
		case vStop, vBandStop:
			if kill {
				continue // 拔线闸在案——killWatch 段接管,判官不重复处置
			}
			st := "1"
			// 破带判平 stopType 恒 "1" 回收形（卖存货回 quote=票面钦定
			// 语义）；亏损判平走 kill_stop_type 可配（O-62131）。
			if k == vStop {
				if v, err := r.cfg.GetFloat("okxgrid.kill_stop_type"); err == nil && v == 2 {
					st = "2"
				}
			}
			if err := r.ad.Stop(ctx, c.algo, c.inst, st); err != nil {
				r.esc(ctx, "okxgrid_verdict_stop_fail", "钱径",
					fmt.Sprintf("bot#%d %s 判平(stopType=%s)venue 停败（下拍重试）: %v", c.id, c.inst, st, err))
				continue
			}
			if _, err := r.pool.Exec(ctx,
				`UPDATE fin_bot_order SET state='stopped',stopped_at=now() WHERE id=$1`, c.id); err != nil {
				return err
			}
			kind := "判平"
			if k == vBandStop {
				kind = "判平·破带"
			} else if ladderStop {
				kind = "判平·阶梯"
			}
			r.note(ctx, fmt.Sprintf("判例:bot#%d %s %s——%s（venue 已停回收形%s）", c.id, c.inst, kind, why, st))
			log.Printf("[okxgrid] bot#%d %s: %s", c.id, kind, why)
		case vScale:
			par, aggOK := 0, agg+vc.scaleSize <= vc.aggCap
			_ = r.pool.QueryRow(ctx,
				`SELECT count(*) FROM fin_bot_order WHERE inst_id=$1 AND state='launched'`,
				c.inst).Scan(&par)
			// O-70510：阶梯档闸+族帽余量——判加须 sug≥scale_min_tier
			// （无证据=-1 fail-closed 永不放大）∧ inst 实配+新增≤
			// ladder.cap（键缺=无约束让位）。
			if !sw || kill || !aggOK || par >= vc.maxParallel ||
				!lxScaleOK(c.ladderTier, vc.scaleMinTier,
					instInv[c.venue+"|"+c.inst], vc.scaleSize,
					c.ladderCap, c.ladderCapOK) {
				continue
			}
			var p struct {
				MaxPx, MinPx float64
				GridNum      int
			}
			if err := json.Unmarshal(c.params, &p); err != nil || p.MaxPx <= p.MinPx || p.GridNum < 2 {
				continue
			}
			if err := r.ensureFunds(ctx, quoteCcy(c.inst), vc.scaleSize); err != nil {
				var br errBalanceRead
				if !errors.As(err, &br) {
					r.esc(ctx, "okxgrid_verdict_scale_hold", "钱径",
						fmt.Sprintf("bot#%d %s 判加 $%.0f 资金棒歧态——禁自动重试（歧态势铁律）: %v", c.id, c.inst, vc.scaleSize, err))
				}
				continue
			}
			algoID, err := r.ad.Launch(ctx, LaunchReq{
				InstID: c.inst, MaxPx: p.MaxPx, MinPx: p.MinPx,
				GridNum: p.GridNum, QuoteSz: vc.scaleSize,
				AlgoClID: fmt.Sprintf("ogv%dx%d", c.id, par+1),
			})
			if err != nil {
				if launchDefinite(err) {
					r.esc(ctx, "okxgrid_verdict_scale_fail", "钱径",
						fmt.Sprintf("bot#%d %s 判加拉起败（$%.0f）: %v", c.id, c.inst, vc.scaleSize, err))
				}
				continue // 不确定态——不补单（歧态势铁律,下拍不判同因重试?快照变则重判）
			}
			params, _ := json.Marshal(map[string]any{
				"maxPx": p.MaxPx, "minPx": p.MinPx, "gridNum": p.GridNum,
				"quoteSz": vc.scaleSize, "runType": "1", "source": "verdict-scale", "parent_bot": c.id,
			})
			if _, err := r.pool.Exec(ctx, `INSERT INTO fin_bot_order
				(venue,inst_id,algo_id,algo_ord_type,params,state)
				VALUES('okx',$1,$2,'grid',$3,'launched')`, c.inst, algoID, params); err != nil {
				return err
			}
			agg += vc.scaleSize
			r.note(ctx, fmt.Sprintf("判例:bot#%d %s 判加 $%.0f——%s（阶梯=%s 新 bot algoId=%s 平行第%d台）",
				c.id, c.inst, vc.scaleSize, why, lxTierName(c.ladderTier), algoID, par+1))
			log.Printf("[okxgrid] bot#%d 判加: %s", c.id, why)
		}
		// 收割判（独立于平/加——产利落 quote 回笼）
		if c.s.gridP >= vc.harvestMin {
			var last time.Time
			_ = r.pool.QueryRow(ctx,
				`SELECT max(ts) FROM ops_event WHERE seat='okxgrid' AND note LIKE $1`,
				"%bot#"+fmt.Sprint(c.id)+" %收割%").Scan(&last)
			if time.Since(last).Seconds() < vc.harvestCoolS && !last.IsZero() {
				continue
			}
			got, err := r.ad.WithdrawIncome(ctx, c.algo)
			if err != nil {
				r.esc(ctx, "okxgrid_harvest_fail", "钱径",
					fmt.Sprintf("bot#%d %s 收割败（grid_profit=%.2f≥阈%.0f）: %v", c.id, c.inst, c.s.gridP, vc.harvestMin, err))
				continue
			}
			r.note(ctx, fmt.Sprintf("判例:bot#%d %s 收割 $%.2f→quote（grid_profit 达阈）", c.id, c.inst, got))
		}
	}
	return nil
}

func (r *Runner) note(ctx context.Context, note string) {
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,note) VALUES('okxgrid','判例',$1)`, note); err != nil {
		log.Printf("[okxgrid] 判例行写败: %v", err)
	}
}
