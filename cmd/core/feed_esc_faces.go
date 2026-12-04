// feed_esc_faces.go —— 断流鲜度面升件判（feed_esc.go 行数棘轮拆分件
// O-46378 修三：同根面簇并逻辑随迁——判据语义零动；O-60840 deployEscCheck
// 随迁同件——feed_esc.go 棘轮顶格禁新增，部署面探与 deployGraceActive
// 同文件聚面，判据语义零动）。
package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// escClusterMinFaces 同根面簇并阈（O-46378 修三）——簇内同死面数≥N
// 整簇并一升件。N=2 钉死判据：实证 flap 对=okxws WS 行情+买五档 depth5
// 同分钟齐死（同 o-collecto 公共 WS 单连接，11-26~11-28 每簇皆对），
// 同连接余面（ticks/funding 异频道）实测不陪葬——同死谱恒=2，N=3 则
// 簇判永不触发机制空转；N=2=实证对同死阈，单面死仍逐件径不误吞。
const escClusterMinFaces = 2

// feedEscCheck 鲜度面逐件判——面死转升件/复绿转自闭。
// O-46378 修三 同根面簇并：root 非空面=同连接同死域（OKX公共WS簇=
// o-collecto 公共 WS 单连接四面）——簇内同死面数≥escClusterMinFaces 时
// 整簇并一升件（scope=簇键，note 列同死面+末鲜），未达阈逐面原判。
// 簇沿每拍必评（簇死→活翻转复绿行不丢）；簇活期死面不逐面火（双报=
// 簇判失效），簇散后逐面径自然复岗——单面残死照升不误吞。
func (c coreService) feedEscCheck(ctx context.Context, deadSince map[string]time.Time) {
	comps := healthComps()
	type faceEval struct {
		b       compBeat
		dead    bool
		lastTxt string
		skip    bool // 本拍让位（读件败/部署窗豁免）——不判不误报
	}
	evals := make([]faceEval, 0, len(comps))
	for _, b := range comps {
		var ts *time.Time
		if err := c.pool.QueryRow(ctx, b.query).Scan(&ts); err != nil {
			evals = append(evals, faceEval{b: b, skip: true})
			continue
		}
		e := faceEval{b: b, lastTxt: "零行"}
		if ts == nil {
			e.dead = b.zeroNote == "" // 语义空态面（zeroNote 在案）零行非死
		} else {
			e.dead = time.Since(*ts) > b.dead
			e.lastTxt = fmt.Sprintf("末鲜 %s（陈 %s）", ts.UTC().Format("01-02 15:04Z"), time.Since(*ts).Round(time.Second))
		}
		// 工单#56157 空仓语义合成：陈行死判遇空仓态（flatQuery 真）改看
		// 活性谕面——push-on-change 流空仓期静默属设计非死。谕面死则照死
		// （同本面 dead 阈——谕面自有更低阈升件面兜底不双报瞬态）；
		// 仓态/谕面读败=保持原判（fail-closed 不豁免）。
		if e.dead && ts != nil && b.flatQuery != "" {
			var flat bool
			if ferr := c.pool.QueryRow(ctx, b.flatQuery).Scan(&flat); ferr == nil && flat {
				var fts *time.Time
				if qerr := c.pool.QueryRow(ctx, b.flatDeadQuery).Scan(&fts); qerr == nil {
					e.dead = fts == nil || time.Since(*fts) > b.dead
					flatTxt := "谕面鲜"
					if fts == nil {
						flatTxt = "谕面零行"
					} else if e.dead {
						flatTxt = fmt.Sprintf("谕面陈 %s", time.Since(*fts).Round(time.Second))
					}
					e.lastTxt = fmt.Sprintf("末鲜 %s（陈 %s——空仓静默设计,活性判据=%s）",
						ts.UTC().Format("01-02 15:04Z"), time.Since(*ts).Round(time.Second), flatTxt)
				}
			}
		}
		// O-46745 部署重建窗豁免：deployGrace>0 面死判遇窗内 DEPLOY rc=0
		// =本拍让位不判（inflightActive debounce 同构——不降阈只跳过；
		// 让位非复绿：窗内既死态续记不误销既有升件，窗外真断照升）。
		if e.dead && b.deployGrace > 0 && c.deployGraceActive(ctx, b.deployGrace) {
			evals = append(evals, faceEval{b: b, skip: true})
			continue
		}
		evals = append(evals, e)
	}
	// 同根面分组（root 空=独立面逐件径；单成员簇同独立面语义）
	groups := map[string][]int{}
	for i, e := range evals {
		if e.b.root != "" {
			groups[e.b.root] = append(groups[e.b.root], i)
		}
	}
	clusterDead := map[int]bool{} // 簇活期被覆盖的死面 idx（不逐面火）
	for root, idxs := range groups {
		if len(idxs) < 2 {
			continue
		}
		deadN := 0
		var deadNames []string
		for _, i := range idxs {
			if evals[i].dead {
				deadN++
				deadNames = append(deadNames, evals[i].b.name+"("+evals[i].lastTxt+")")
			}
		}
		c.escEdgeUV(ctx, deadSince, "断流", root, "@", deadN >= escClusterMinFaces,
			func() string {
				return fmt.Sprintf("面断流簇 %s：同死面 %d/%d——%s——同根并件（同连接面齐死=一根因一升件，O-46378）",
					root, deadN, len(idxs), strings.Join(deadNames, "、"))
			})
		if deadN >= escClusterMinFaces {
			for _, i := range idxs {
				if evals[i].dead {
					clusterDead[i] = true
				}
			}
		}
	}
	for i, e := range evals {
		if e.skip || clusterDead[i] {
			continue
		}
		c.escEdgeUV(ctx, deadSince, "断流", e.b.name, "@", e.dead, func() string {
			return fmt.Sprintf("面断流 %s：%s——超 dead 阈 %s。%s", e.b.name, e.lastTxt, e.b.dead, e.b.fix)
		})
	}
}

// deployGraceActive 部署重建窗探测（O-46745）：最近 DEPLOY rc=0 落地
// 时刻距今 < grace=窗内真。谓词同 selfstate_beat 最近成功部署口径；
// 读败=窗外（fail-closed 照判——部署账读不到不豁免，宁可误报不漏报）。
func (c coreService) deployGraceActive(ctx context.Context, grace time.Duration) bool {
	var ts *time.Time
	if err := c.pool.QueryRow(ctx, `SELECT max(ts) FROM ops_event
		WHERE seat='DEPLOY' AND event='部署' AND note LIKE '%rc=0%'`).Scan(&ts); err != nil {
		return false
	}
	return ts != nil && time.Since(*ts) < grace
}

// deployEscCheck 部署面缺口探（业主令「资金分配归 RSI 决」进水口）：
// ①cap_hit——live+probe 族需额 ≥90% 敞口闸（闸到顶=事实非判词）
// ②idle_capital——需额 <25% 净值 ∧ live 族在册（资本闲置=事实非判词）
// 判词归唤知会话（runbook 资金闸档）——探针只述实数不带结论。
func (c coreService) deployEscCheck(ctx context.Context, deadSince map[string]time.Time) {
	var eq *float64
	if err := c.pool.QueryRow(ctx, `SELECT equity FROM md_equity_curve
		WHERE ccy='NAV' AND ts>now()-interval '48 hours'
		ORDER BY ts DESC LIMIT 1`).Scan(&eq); err != nil || eq == nil || *eq <= 0 {
		return // 净值读件缺/陈值=不判（禁假证据升件——NAV 日拍件陈>48h 与零行同语义，升件#9575）
	}
	var demand float64
	if err := c.pool.QueryRow(ctx, `SELECT coalesce(sum(notional_usd),0)
		FROM fin_strategy WHERE state IN ('live','probe')`).Scan(&demand); err != nil {
		return
	}
	var liveN int
	_ = c.pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy WHERE state='live'`).Scan(&liveN)
	exp := c.cfgF("risk.max_exposure_usd")
	notional := c.cfgF("risk.max_notional_usd")
	util := fmt.Sprintf("%.0f", 100*demand/maxf(exp, 1))
	facts := fmt.Sprintf("净值=%.0f 需额=%.0f(live×%d+probe) 敞口闸=%.0f 单笔闸=%.0f 利用率=%s%%",
		*eq, demand, liveN, exp, notional, util)
	c.escEdgeUV(ctx, deadSince, "资金闸", "cap_hit", util,
		exp > 0 && demand >= 0.9*exp, func() string {
			return fmt.Sprintf("敞口闸到顶：%s——live/probe 族需额已贴闸（部署面事实，阈值判词归唤知会话）", facts)
		})
	// idle_capital 已随减法 B 批平移入 ops_state 视件（fin_0202——
	// 「不升件不唤醒」钦定;本探只余 cap_hit 闸到顶升件）。
}
