// yieldrun.go —— 双条件选品臂拍内段（O-49274）：scanSurface 主评估环
// 之后同面追加——USDT 计价集逐品 EvaluateYield 落卡（persistEval 同链
// 提案/业主域分流）+报价排序面 ops_event 行（近档高息排前远档薄息
// 垫底现形）。判据热启 research.dcd.yield_*（缺键=钦定默认
// 1.15/3/0——判词锚定值非可缺判据，故不 fail-closed；earn_apy 缺=
// 逐品 unevaluable 由 EvaluateYield 显形）。
package dcd

import (
	"context"
	"encoding/json"
	"log"
	"math"
)

// scanItem 主环收集件（spot/avail/generic 评估复用——yield 段不重取数
// 不重复 venue 调用）。
type scanItem struct {
	prod Product
	spot float64
	av   float64
	ok   bool // availOf ok——false=判据缺位
}

// yieldParams 双条件律判据读（钦定默认底——业主锚价 yield_anchor_px
// >0 覆盖现价档；热启可调）。
func (r *Runner) yieldParams() YieldParams {
	var yp YieldParams
	yp.AnchorMult = r.cfgFloatOr("research.dcd.yield_anchor_mult", 1.15)
	yp.APRMul = r.cfgFloatOr("research.dcd.yield_apr_mult", 3)
	yp.AnchorPx = r.cfgFloatOr("research.dcd.yield_anchor_px", 0)
	return yp
}

func (r *Runner) cfgFloatOr(key string, def float64) float64 {
	if v, err := r.cfg.GetFloat(key); err == nil {
		return v
	}
	return def
}

// yieldPass 双条件评估段+报价面（调用侧=scanSurface 尾——items=USDT
// 计价集；earn_apy 按锁仓币分组缓存零 N+1）。
func (r *Runner) yieldPass(ctx context.Context, s Surface, items []scanItem,
	p Params, tplOn map[string]bool) error {
	yp := r.yieldParams()
	earnCache := map[string]*float64{}
	earnOf := func(venue, ccy string) float64 {
		k := venue + "|" + ccy
		if v, hit := earnCache[k]; hit {
			if v == nil {
				return 0
			}
			return *v
		}
		v := EarnAPYVenue(ctx, r.pool, venue, ccy)
		earnCache[k] = v
		if v == nil {
			return 0
		}
		return *v
	}
	var rows []QuoteRow
	for _, it := range items {
		avail := it.av
		if !it.ok {
			avail = -1
		}
		e := EvaluateYield(it.prod, it.spot, avail, earnOf(s.Venue, lockedCcyOf(it.prod)), yp, p)
		// 方向叠闸同主环律——yield proposed 撞在途同向提案=duplicate。
		if e.Verdict == "proposed" {
			dup, err := r.directionStacked(ctx, it.prod.Uly, e.Template)
			if err != nil {
				return err
			}
			if dup {
				e.Verdict, e.Reason = "rejected", "duplicate_direction"
			}
		}
		if err := r.persistEval(ctx, e, tplOn); err != nil {
			return err
		}
		rows = append(rows, quoteRowOf(it.prod, it.spot, e, yp))
	}
	return r.emitQuoteFace(ctx, s, yp, rows)
}

// quoteRowOf 报价行投影（RankQuotes 同构——单品直投影复用排序键）。
func quoteRowOf(p Product, spot float64, e Eval, yp YieldParams) QuoteRow {
	row := QuoteRow{ProductID: p.ProductID, Uly: p.Uly, Direction: p.Direction,
		Strike: p.Strike, APR: p.AnnualizedYield, TermDays: e.TermDays,
		Pass: e.Verdict == "proposed", Reason: e.Reason}
	if spot > 0 {
		row.DistPct = math.Abs(p.Strike-spot) / spot * 100
		if a := floorOf(p, spot, yp); a > 0 {
			row.AnchorPct = (p.Strike/a - 1) * 100
		}
	}
	switch ad := math.Abs(row.AnchorPct); {
	case ad <= 5:
		row.Tier = "near"
	case ad <= 15:
		row.Tier = "mid"
	default:
		row.Tier = "far"
	}
	return row
}

// emitQuoteFace 报价排序面落 ops_event（fin 正本池——r.fin 缺席=写径
// 缺显形不静默；行=JSON top40 过闸在前，远档薄息垫底现形验收面）。
func (r *Runner) emitQuoteFace(ctx context.Context, s Surface, yp YieldParams,
	rows []QuoteRow) error {
	if r.fin == nil {
		r.rej.Inc("gap_writer_missing")
		log.Printf("WARN [research/dcd] 面 %s/%s 报价面写径缺（fin 池未挂）", s.Venue, s.Surface)
		return nil // 写径缺不炸评估主径——提案链已各自显形
	}
	sortQuoteRows(rows)
	const cap = 40
	show := rows
	if len(show) > cap {
		show = show[:cap]
	}
	body := map[string]any{
		"surface": s.Surface, "venue": s.Venue,
		"anchor_mult": yp.AnchorMult, "apr_mult": yp.APRMul, "anchor_px": yp.AnchorPx,
		"total": len(rows), "pass": countPass(rows), "rows": show,
	}
	note, _ := json.Marshal(body)
	_, err := r.fin.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('research/dcd','量表','dcd_quote_surface',$1)`, string(note))
	return err
}

func sortQuoteRows(rows []QuoteRow) {
	// 与 RankQuotes 同序：过闸在前→锚档邻近升序→APR 降序；拒组 APR 降序。
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0; j-- {
			if !lessQuote(rows[j], rows[j-1]) {
				break
			}
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

func lessQuote(a, b QuoteRow) bool {
	if a.Pass != b.Pass {
		return a.Pass
	}
	if a.Pass {
		ai, aj := math.Abs(a.AnchorPct), math.Abs(b.AnchorPct)
		if ai != aj {
			return ai < aj
		}
		return a.APR > b.APR
	}
	return a.APR > b.APR
}

func countPass(rows []QuoteRow) int {
	n := 0
	for _, r := range rows {
		if r.Pass {
			n++
		}
	}
	return n
}
