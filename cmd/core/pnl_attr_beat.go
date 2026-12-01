// pnl_attr_beat.go —— 策略级盈亏归因量表探（业主令 2026-11-12①：
// 盈利报告只有合计口径,live34 谁赚谁赔不可分——策略/族级净盈亏
// 日行入 ops_event 并与账房盈亏桶互证；账房器官 booksBeat 零改动，
// 口径设计归 system 裁）。
//
//	归因径=fin_cashflow.position_ref→fin_position.strategy_ref→
//	fin_strategy(inst_id+template_ref 落签);无 position 链行=未归因
//	桶（不虚构策略归）——Σ(归因+未归因) 对同基盈亏桶实差即咬合差,
//	口径漂移显数不藏。
//	窗=同 booksBeat NAV 锚式（同 equity 帧对）+净产口径正向归因单源
//	fin_pnl_bucket（O-52775——行集读全桶不滤：对冲/金库/bot/演习/
//	未归因显名成列零值不显,策略桶仍按仓链+clOrdId 回指链分列）;
//	「未归因」漏项显形升件:7d |Σ unattributed|>1USD→escEdgeUV
//	class='pnl_unattributed' scope='fin_pnl_bucket'（新漏项族入
//	归因册前不静默计入策略）。
//	只落量表账页不升件——排序/互证是读面,判词归读者。
package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// pnlAttrEvery 归因日帧（量表族同拍——指纹异即重报,同纹 20h 续）。
const pnlAttrEvery = 20 * time.Hour

// pnlAttrShow 账页分列上界——赚列/赔列各取头三,余归「他n策」计。
const pnlAttrShow = 3

// pnlUnattrUSD 未归因显形阈——7d |Σ unattributed| 超此=新漏项族升件
// （O-52775；底噪实测 |Σ|<0.05,阈取 1USD 二十倍余量防误报）。
const pnlUnattrUSD = 1.0

// pnlBucketNames 分桶分列钦定名序（对冲/金库/bot/演习/未归因——
// spec 钦定序,零值不显）。
var pnlBucketNames = []struct{ key, name string }{
	{"hedge", "对冲"}, {"treasury", "金库"}, {"bot", "bot费"},
	{"drill", "演习"}, {"unattributed", "未归因"},
}

type pnlAttrRow struct {
	strat, tmpl, inst, bucket string
	sum                       float64
	n                         int
}

func (c coreService) pnlAttrBeat(ctx context.Context, deadSince map[string]time.Time) {
	// ① 窗锚同 booksBeat（NAV 帧对）——与账房同窗才谈互证。
	var tsNow, tsPrev time.Time
	if err := c.pool.QueryRow(ctx, `SELECT ts FROM md_equity_curve
		WHERE ccy='NAV' ORDER BY ts DESC LIMIT 1`).Scan(&tsNow); err != nil {
		return
	}
	if err := c.pool.QueryRow(ctx, `SELECT ts FROM md_equity_curve
		WHERE ccy='NAV' AND ts<=$1 ORDER BY ts DESC LIMIT 1`,
		tsNow.Add(-pnlAttrEvery)).Scan(&tsPrev); err != nil {
		return // 无前帧=窗不成立（首拍/断供窗让位,同账房律）
	}
	// ② 分列（策略桶按仓链+clOrdId 回指链归因;非策略桶按桶名收列）。
	rows, err := c.pool.Query(ctx, `SELECT coalesce(s.id::text,'unattr'),
		coalesce(s.template_ref,'-'), coalesce(s.inst_id,'-'),
		sum(c.amount), count(*), c.bucket FROM fin_pnl_bucket c
		LEFT JOIN fin_position p ON c.position_ref=p.id
		LEFT JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND b.id=c.source_ref
		LEFT JOIN fin_order_leg ol ON ol.cl_ord_id=b.raw->>'clOrdId'
		LEFT JOIN fin_execution e ON e.id=ol.execution_id
		LEFT JOIN fin_strategy s ON s.id=coalesce(p.strategy_ref, e.strategy_ref)
		WHERE c.occurred_at>$1 AND c.occurred_at<=$2
		GROUP BY 1,2,3,c.bucket ORDER BY sum(c.amount) DESC`, tsPrev, tsNow)
	if err != nil {
		return
	}
	var rs []pnlAttrRow
	for rows.Next() {
		var r pnlAttrRow
		if rows.Scan(&r.strat, &r.tmpl, &r.inst, &r.sum, &r.n, &r.bucket) == nil {
			rs = append(rs, r)
		}
	}
	rows.Close()
	// ③ 未归因显形升件——与窗内分列无关径（窗空/分列败漏项仍须显形）：
	//    7d |Σ unattributed|>阈=新非策略活动漏进净产口径升件一次。
	var un7 float64
	_ = c.pool.QueryRow(ctx, `SELECT coalesce(sum(amount),0) FROM fin_pnl_bucket
		WHERE bucket='unattributed' AND occurred_at>now()-interval '7 days'`).Scan(&un7)
	unDead := un7 > pnlUnattrUSD || un7 < -pnlUnattrUSD
	c.escEdgeUV(ctx, deadSince, "pnl_unattributed", "fin_pnl_bucket",
		fmt.Sprintf("%.0f", un7), unDead, func() string {
			return fmt.Sprintf("净产口径未归因漏项显形：7d Σ%+.2f 超阈±%.0fUSD——新非策略活动面须入 bucket 归因册（分 inst 明细前5:%s）",
				un7, pnlUnattrUSD, c.unattrLens(ctx))
		})
	if len(rs) == 0 {
		return // 窗内零现金行=无话可述（窗存而账空,不报空页）
	}
	// ④ 咬合件——同基盈亏桶全桶（两查询实差=口径漂移显数）。
	var earned float64
	_ = c.pool.QueryRow(ctx, `SELECT coalesce(sum(amount),0) FROM fin_pnl_bucket
		WHERE occurred_at>$1 AND occurred_at<=$2 `, tsPrev, tsNow).Scan(&earned)
	attrSum, unattr := 0.0, 0.0
	nStrat := 0
	buckets := map[string]float64{}
	var strat []pnlAttrRow
	for _, r := range rs {
		attrSum += r.sum
		if r.bucket != "strategy" {
			buckets[r.bucket] += r.sum
			continue
		}
		strat = append(strat, r)
		if r.strat == "unattr" {
			unattr += r.sum
		} else {
			nStrat++
		}
	}
	fp := fmt.Sprintf("%.0f|%.0f|%d|%s", attrSum, unattr, nStrat, bucketSig(buckets))
	if !gaugeDue(ctx, c, "pnl_attr_daily", fp, pnlAttrEvery) {
		return
	}
	note := pnlAttrNote(fp, strat, attrSum, unattr, nStrat, earned,
		bucketCols(buckets), tsPrev, tsNow)
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','pnl_attr_daily',$1)`,
		note)
}

// unattrLens 未归因透镜——bucket='unattributed' 7d 分 inst 明细前5
// （升件 note 段;读败=空串 fail-open 同本文件惯例）。
func (c coreService) unattrLens(ctx context.Context) string {
	rows, err := c.pool.Query(ctx, `SELECT coalesce(b.inst_id,'-')||' '||
		round(sum(c.amount),2)||'x'||count(*) FROM fin_pnl_bucket c
		LEFT JOIN fin_venue_bill b ON c.source_table='fin_venue_bill' AND b.id=c.source_ref
		WHERE c.bucket='unattributed' AND c.occurred_at>now()-interval '7 days'
		GROUP BY b.inst_id ORDER BY abs(sum(c.amount)) DESC LIMIT 5`)
	if err != nil {
		return ""
	}
	var segs []string
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			segs = append(segs, s)
		}
	}
	rows.Close()
	return strings.Join(segs, ";")
}

// bucketSig 分桶签名——量表指纹段（同桶集同值不扰,桶集/值异=新纹）。
func bucketSig(m map[string]float64) string {
	var b strings.Builder
	for _, kn := range pnlBucketNames {
		if v, ok := m[kn.key]; ok && v != 0 {
			fmt.Fprintf(&b, "%s:%.0f,", kn.key, v)
		}
	}
	return b.String()
}

// bucketCols 分桶分列文——钦定序零值不显（对冲/金库/bot/演习/未归因）。
func bucketCols(m map[string]float64) string {
	var segs []string
	for _, kn := range pnlBucketNames {
		if v, ok := m[kn.key]; ok && v != 0 {
			segs = append(segs, fmt.Sprintf("%s%+.2f", kn.name, v))
		}
	}
	return strings.Join(segs, " ")
}

// pnlAttrNote 归因账页文（纯函数供 shape 测）——分列赚头/赔头/策未链+
// 分桶列（cols 预拼空=原样）+咬合差,超列余收「他n策」。
func pnlAttrNote(fp string, rs []pnlAttrRow, attrSum, unattr float64, nStrat int,
	earned float64, cols string, tsPrev, tsNow time.Time) string {
	gain := make([]string, 0, pnlAttrShow)
	loss := make([]string, 0, pnlAttrShow)
	otherN, otherSum := 0, 0.0
	rest := rs
	for i := 0; i < len(rest) && len(gain) < pnlAttrShow; i++ {
		if rest[i].strat != "unattr" && rest[i].sum > 0 {
			gain = append(gain, pnlAttrCell(rest[i]))
			rest = append(rest[:i], rest[i+1:]...)
			i--
		}
	}
	for i := len(rest) - 1; i >= 0 && len(loss) < pnlAttrShow; i-- {
		if rest[i].strat != "unattr" && rest[i].sum < 0 {
			loss = append(loss, pnlAttrCell(rest[i]))
			rest = append(rest[:i], rest[i+1:]...)
		}
	}
	for _, r := range rest {
		if r.strat != "unattr" {
			otherN++
			otherSum += r.sum
		}
	}
	bite := attrSum - earned
	tail := ""
	if cols != "" {
		tail = "｜桶 " + cols
	}
	return fmt.Sprintf(
		"v=%s 策略盈亏归因: 窗%.0fh 策动%d Σ%+.2f 对账房盈亏%+.2f 咬合差%+.2f——赚[%s] 赔[%s] 他%d策%+.2f 策未链%+.2f%s",
		fp, tsNow.Sub(tsPrev).Hours(), nStrat, attrSum, earned, bite,
		strings.Join(gain, "|"), strings.Join(loss, "|"), otherN, otherSum, unattr, tail)
}

func pnlAttrCell(r pnlAttrRow) string {
	inst := r.inst
	if len(inst) > 14 {
		inst = inst[:14]
	}
	return fmt.Sprintf("#%s %s(%s)%+.2f", r.strat, inst, r.tmpl, r.sum)
}
