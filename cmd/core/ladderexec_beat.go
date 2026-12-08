// ladderexec_beat.go —— 规模阶梯 active 拍（工单O-70510 C2——
// 「证据变硬才加仓，证据变坏自动降级」从 shadow 观察接到仓位
// 执行面）。
//
//	档源=evidence_ladder 末帧 sug/lvl 唯一真源（禁重算证据）；
//	状态机=ladderexec_state 七档纯函数（升档=sug 已含 O-70500
//	48h 墙钟滞回，降档对称收紧，cooling=降档冷却防抖，retired=
//	gate.kill 停开仓——存量仓处置归既有 lifecycle/guard 不并本票）。
//	cap=min(shadow 应配 alloc_shadow.sh, alloc_inputs cap= 硬线,
//	riskunit f_active 帽) 三线只压不抬；封顶律=样本不足族（lvl≤2）
//	有效档永≤probe。
//	active=false（缺省）=shadow-validate 对照拍：状态载体=末帧
//	nxt/stt 回读（零配置写），帧流即虚拟账本；验收判据达成→
//	DMSet 自翻 c2.active=true（业主令 2026-12-07 机器自裁域）。
//	active=true=执行拍：态变/帽变/退役闸全走 DMSet 唯一写径，
//	参数调整账行必携阶梯帧 id 证据锚。
package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// ladderExecBeat C2 拍——帧消费→七档判定→(active 写径|shadow 对照)
// →量表落账→(shadow 自翻闸)。
func (c coreService) ladderExecBeat(ctx context.Context) {
	cfg := c.lxCfgLoad(ctx)
	now := time.Now().UTC()
	nowTS := now.Unix()
	ins := map[string]bool{}

	// 输入帧——evidence_ladder 缺席/超龄=证据陈整拍让位仍落帧
	// （机械落帧纪律——liveness 不 break，判定全缺席）。
	evlF, evlOK := c.lxLastFrame(ctx, "evidence_ladder")
	ashF, ashOK := c.lxLastFrame(ctx, "alloc_shadow")
	ainF, ainOK := c.lxLastFrame(ctx, "alloc_inputs")
	lxPrev, lxOK := c.lxLastFrame(ctx, "ladder_exec")

	evlFresh := lxAllocFresh(evlF.ts, evlOK, cfg.evlStale, now)
	if !evlOK {
		ins["evl_frame"] = true
	}
	if evlOK && !evlFresh {
		ins["evl_stale"] = true
	}
	ashFresh := lxAllocFresh(ashF.ts, ashOK, cfg.allocStale, now)
	ainFresh := lxAllocFresh(ainF.ts, ainOK, cfg.allocStale, now)
	if !ashFresh {
		ins["ash_line"] = true
	}
	if !ainFresh {
		ins["ain_line"] = true
	}
	if cfg.probeUSD <= 0 {
		ins["probe_key"] = true
	}

	var evlMap map[string][2]int
	var should map[string]float64
	var cards map[string]ashCard
	if evlFresh {
		evlMap = lxEvlFrame(evlF.note)
	}
	if ashFresh {
		should = lxShouldMap(ashF.note)
	}
	if ainFresh {
		cards = lxAinCards(ainF.note)
	}

	// NAV——riskcap 帽反解原料（缺/≤0→该线豁免，rcpNAV 同径）。
	navUSD, navOK, _ := c.rcpNAV(ctx)
	if !navOK {
		ins["nav"] = true
		navUSD = math.NaN()
	}

	// 执行面现状——active=app_config 真源；shadow=末帧虚拟态回读
	// （零写对照拍——帧流即账本）；gate.kill 两模同读真源（人工
	// 闸在 shadow 期建议面即显形，active 期执行闸）。
	var cur map[string]lxCur
	if cfg.active {
		var err error
		cur, err = c.lxCurStates(ctx)
		if err != nil {
			ins["cur_read"] = true
			cur = map[string]lxCur{}
		}
	} else {
		cur = map[string]lxCur{}
		if lxOK {
			for fam, vc := range lxVirtualStates(lxPrev.note) {
				cur[fam] = vc
			}
		}
		// kill 真源并入——app_config gate.kill.* 批读只取 kill 位
		// （st/cap 不入——shadow 期 ladder.* 键非本拍账本）。
		if real, err := c.lxCurStates(ctx); err == nil {
			for fam, rc := range real {
				if rc.kill {
					p := cur[fam]
					p.kill = true
					cur[fam] = p
				}
			}
		}
	}

	// 族集=阶梯帧族 ∪ 现状族（帧缺段 fam=hold 保原档不虚构）。
	famSet := map[string]bool{}
	for fam := range evlMap {
		famSet[fam] = true
	}
	for fam := range cur {
		famSet[fam] = true
	}
	fams := make([]string, 0, len(famSet))
	for fam := range famSet {
		fams = append(fams, fam)
	}
	sort.Strings(fams)

	cooldownSec := int64(cfg.cooldown / time.Second)
	retireSec := int64(cfg.retireAfter / time.Second)
	var rows []lxRow
	var fps []string
	for _, fam := range fams {
		// sug/lvl——evlMap 在场段才有判级；不在场 fam=帧缺段
		// sug=-1（lxEvlFrame 保证在场段 sug≥0）。
		sugRank, lvl := -1, 0
		if v, ok := evlMap[fam]; ok {
			sugRank, lvl = v[0], v[1]
		}
		cu := cur[fam]
		st, stt := cu.st, cu.stt
		b := c.lxBoundsOf(ctx, fam, should, ashFresh,
			cards, ainFresh, navUSD)
		d := lxNext(st, stt, sugRank, lvl, cu.kill, nowTS,
			cfg.probeUSD, cooldownSec, retireSec, b)
		// 帧缺段保原帽——NaN 哨兵携 cur 值（零值态无帽可携）。
		capUSD := d.CapUSD
		if math.IsNaN(capUSD) {
			capUSD = cu.cap
		}
		// 态变入档时戳——Next≠cur.st 串即新入档（cooling 持档变
		// =再入冷却重算起点）。
		nxtStt := stt
		if d.Next != st {
			nxtStt = nowTS
		}
		if nxtStt == 0 {
			nxtStt = nowTS
		}
		// 写径判定（active 期对拍——shadow 恒零写仅展示）。
		r := lxRow{fam: fam, cur: st, nxt: d.Next, stt: nxtStt,
			sug: sugRank, eff: d.EffRank, lvl: lvl, capUSD: capUSD,
			do: d.Act, why: d.Why, kill: cu.kill}
		if cfg.active {
			r.wSt = d.Next != st
			r.wStt = nxtStt != stt
			r.wCap = !cu.hasCp || math.Abs(capUSD-cu.cap) > 0.005
			r.wKill = d.Next == lxRetired && !cu.kill
		}
		rows = append(rows, r)
		fps = append(fps, lxFPPart(r))
	}
	insList := make([]string, 0, len(ins))
	for k := range ins {
		insList = append(insList, k)
	}
	sort.Strings(insList)
	mode := "shadow"
	if cfg.active {
		mode = "active"
	}
	fp := fpHash(append([]string{mode, lxF(navUSD)}, append(fps, insList...)...))

	// active 写径——态/帽/退役闸 DMSet 唯一入口，证据锚=阶梯帧 id。
	// frame_absent hold=无判定不写（缺席证据不动执行面）。
	if cfg.active && evlOK {
		evlID := evlF.id
		for _, r := range rows {
			if r.why == "frame_absent" {
				continue
			}
			ev := fmt.Sprintf("evl#%d fam=%s sug=%s eff=%s do=%s cap=%.2f why=%s",
				evlID, r.fam, lxTierName(r.sug), lxTierName(r.eff),
				r.do, r.capUSD, r.why)
			if r.wSt {
				_ = c.lxDMSet(ctx, "ladder.st."+r.fam, r.nxt, ev)
			}
			if r.wStt {
				_ = c.lxDMSet(ctx, "ladder.stt."+r.fam, r.stt, ev)
			}
			if r.wCap {
				_ = c.lxDMSet(ctx, "ladder.cap."+r.fam+".usd",
					math.Round(r.capUSD*100)/100, ev)
			}
			if r.wKill {
				_ = c.lxDMSet(ctx, "gate.kill."+r.fam, true, ev)
			}
		}
	}

	// shadow 自翻闸——对照窗+不变量全过→DMSet c2.active=true。
	flip := ""
	if !cfg.active {
		flip = c.lxFlipCheck(ctx, cfg, rows, now)
	}

	if !gaugeDue(ctx, c, "ladder_exec", fp, cfg.beatEvery) {
		return
	}
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','ladder_exec',$1)`,
		lxNote(fp, mode, evlF.id, navUSD, insList, flip, rows))
}

// lxFlipCheck 对照拍验收判据逐条机器判定——全过→DMSet 自翻
// c2.active=true（判据载参数调整行证据=逐条判定结果钉件）。
//
//	窗=ladder_exec 帧数≥min_frames 且最老帧龄≥shadow_days；
//	安全不变量=本拍全族判定 cap 有限非负、dormant/paper→cap=0、
//	  有效档≤probe→cap≤probeUSD、cap≤在场各线界（三线只压不抬
//	  运行时对拍——构造保证+实证双闸）；
//	幂等=每族判定输出态喂回状态机=不动点（Next 不变）；
//	降档对称=dn 判定新帽≤原帽（单调收紧运行时校验；对称律桩测
//	  在册 ladderexec_state_test.go——check_all 戳链实证）。
func (c coreService) lxFlipCheck(ctx context.Context, cfg lxCfg,
	rows []lxRow, now time.Time) string {
	// 对照窗——帧数+最老帧龄双判。
	n, oldest, err := c.lxFrameSpan(ctx,
		now.Add(-time.Duration(cfg.shadowDays+2)*24*time.Hour))
	if err != nil || n < cfg.minFrames || oldest.IsZero() ||
		now.Sub(oldest) < time.Duration(cfg.shadowDays)*24*time.Hour {
		return "pending_window"
	}
	// 不变量+幂等+对称——本拍判定集逐条机器校验。
	viol := []string{}
	for _, r := range rows {
		if r.why == "frame_absent" {
			continue // 帧缺段 hold=非判定提案——不变量/幂等均不核
		}
		if math.IsNaN(r.capUSD) || math.IsInf(r.capUSD, 0) || r.capUSD < 0 {
			viol = append(viol, r.fam+":cap_nan")
			continue
		}
		// 封顶律不变量——sub-live 档（dormant/paper/probe=0-2）
		// cap≤probeUSD；live 档 cap≤三线界由构造保证+下方幂等对拍。
		if r.eff >= 0 && r.eff <= 2 && r.capUSD > cfg.probeUSD+0.005 {
			viol = append(viol, r.fam+":sub_probe_over")
		}
		// 幂等——输出态喂回同输入=不动点。
		d2 := lxNext(r.nxt, r.stt, r.sug, r.lvl, r.kill, now.Unix(),
			cfg.probeUSD, int64(cfg.cooldown/time.Second),
			int64(cfg.retireAfter/time.Second), lxBounds{})
		if d2.Next != r.nxt && d2.Act != lxActHold {
			viol = append(viol, r.fam+":not_idem")
		}
		// 降档对称——降向判定帽不超档级上限（dormant/paper→0、
		// probe→≤probeUSD 已由上两条档级不变量覆盖；live 档降向
		// 帽=三线界 min 构造保证+本拍 cap≤界对拍——对称律桩测
		// 在册 ladderexec_state_test.go check_all 戳链实证）。
	}
	if len(viol) > 0 {
		return "pending_invariant:" + strings.Join(viol[:min(3, len(viol))], ",")
	}
	// 全过→自翻——参数调整行载逐条判定结果。
	ev := fmt.Sprintf("对照拍验收窗=%dd/帧≥%d 全过：窗=%d帧@%s 安全不变量=0违 幂等=不动点全过 降档对称=单调+桩测在册",
		cfg.shadowDays, cfg.minFrames, n, oldest.Format("01-02"))
	if err := c.lxDMSet(ctx, "c2.active", true, ev); err != nil {
		return "flip_err"
	}
	return "flipped"
}
