// famedge_beat.go —— 族证据账量表探（工单O-52776——「一个赚钱法有没有
// 效」的证据单位=族按日聚类：纸簿日收益 r_d=pnl_d÷在册名义归一、真簿
// R 倍数按入场日聚类、判读词=证据标签非判据禁接任何开仓/毕业/退役/
// 熔断闸；canon=skills/策略评估与仓位⑤+经济库 evidence-unit-family-
// not-trade——业主 11-19 裁「有效样本按日尺度」（工单#25524）证(a)
// 读面）。
//
//	纸簿=30 UTC 日窗：日 pnl=Σfin_paper_fill.amount_usd（kind∈
//	pnl/fee/funding/swap）；日名义 n_d=Σ在册 notional_usd（纸面期
//	created 日≤d≤首次离开 paper transition 日；未离开=至今）——
//	名义中途变更（250→50）下美元序列不可比，归一后才可聚类。
//	真簿=90 日窗已平仓：净额=Σfin_cashflow.amount（kind∈trade_pnl/
//	fee/funding_settle，ccy∈USDT/USD）；R_i=net_i÷(notional×stop)，
//	stop=app_config lifecycle.dir.stop_frac 缺省 legset.DirStopDefFrac；
//	排 simdrill% 模板与 venue='sim'。
//	判读=证据不足（平<30∨入场日<15）/真簿下界>0/真簿上界<0/未分胜负
//	——标签非判据，升闸与否归业主钦定对拍。
package main

import (
	"context"
	"fmt"
	"time"

	"o/internal/platform/execfam"
)

// famEdgeEvery 族证据账拍节（20h——指纹异即重报，同纹续至期）。
const famEdgeEvery = 20 * time.Hour

const (
	famEdgePaperDays = 30 // 纸簿 UTC 日窗
	famEdgeCorrDays  = 10 // 族间相关最小共同日数
)

// famEdgeInterval 策略纸面期（UTC 日粒度：created 日≤d≤首次离开
// paper 态 transition 日；未离开=至今——leave=""）。
type famEdgeInterval struct {
	notional float64
	dir      string
	start    string
	leave    string
}

// famEdgePaperSec 纸簿段（30 UTC 日窗——r_d 归一序列+附属读数）。
type famEdgePaperSec struct {
	rd       []float64          // r_d 日序（窗内 n_d>0 日）
	rdMap    map[string]float64 // 日→r_d（族间相关对齐面）
	nDays    int
	mean     float64
	sd       float64
	t        float64
	lb       float64
	sumUSD   float64
	top2     float64 // 头2日占比（Σ≤0→NaN）
	shortPC  float64 // 空头占比 0..1
	nStrat   int
	denomUSD float64 // ret_day 资本分母=样本日Σ在册名义均值（n_d>0 日）
}

// famEdgeRealSec 真簿段（90 日窗已平仓——R 倍数按入场日聚类）。
type famEdgeRealSec struct {
	closed    int
	entryDays int
	wins      int
	meanR     float64
	sdR       float64
	tR        float64
	lbR       float64
	ubR       float64
	sumR      float64
	sumUSD    float64
	winLB     float64
	needN     int
	verdict   string
}

// famEdgeFam 单族产出段（paper/real=nil=该段读败——note 记「?」降级）。
type famEdgeFam struct {
	name  string
	paper *famEdgePaperSec
	real  *famEdgeRealSec
}

type famEdgePair struct {
	a, b string
	r, z float64
}

func (c coreService) famEdgeBeat(ctx context.Context, deadSince map[string]time.Time) {
	fams, err := c.famEdgeSet(ctx)
	if err != nil || len(fams) == 0 {
		return
	}
	now := time.Now().UTC()
	day0 := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	pStart := day0.AddDate(0, 0, -(famEdgePaperDays - 1))
	pEnd := day0.AddDate(0, 0, 1)
	stop := famEdgeStopFrac(c.cfg)

	var outs []famEdgeFam
	var fps []string
	for _, fam := range fams {
		out := famEdgeFam{name: fam}
		if p, err := c.famEdgePaper(ctx, fam, pStart, pEnd); err == nil {
			out.paper = p
		}
		if r, err := c.famEdgeReal(ctx, fam, stop); err == nil {
			out.real = r
		}
		outs = append(outs, out)
		fps = append(fps, famEdgeFPPart(out))
	}
	pairs := famEdgePairs(outs)
	for _, p := range pairs {
		fps = append(fps, fmt.Sprintf("corr|%s~%s|%.6g|%.6g", p.a, p.b, p.r, p.z))
	}
	fp := fpHash(fps)
	if !gaugeDue(ctx, c, "family_edge", fp, famEdgeEvery) {
		return
	}
	_, _ = c.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('探测席','量表','family_edge',$1)`,
		famEdgeNote(fp, outs, pairs))
}

// famEdgeSet 族集=execfam.PaperOnlyList() 中近 30 日有纸面 fill 或
// 近 90 日有真钱平仓者（真仓排 simdrill% 模板与 venue='sim'）。
func (c coreService) famEdgeSet(ctx context.Context) ([]string, error) {
	rows, err := c.pool.Query(ctx, `SELECT template_ref FROM (
		SELECT DISTINCT s.template_ref FROM fin_paper_fill f
			JOIN fin_strategy s ON f.strategy_id=s.id
			WHERE s.template_ref=ANY($1) AND f.ts > now() - interval '30 days'
		UNION
		SELECT DISTINCT s.template_ref FROM fin_position p
			JOIN fin_strategy s ON p.strategy_ref=s.id
			WHERE s.template_ref=ANY($1) AND p.closed_at > now() - interval '90 days'
			  AND s.template_ref NOT LIKE 'simdrill%' AND s.venue <> 'sim'
	) x ORDER BY 1`, execfam.PaperOnlyList())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}
