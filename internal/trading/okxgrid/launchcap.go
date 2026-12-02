// launchcap.go —— 拉起投入帽评估挂点件（O-54613 B2——行棘轮同业归位）：
// 层数×层名义单位口径——uNot=evidence line_notional 缺则 inv/NLines
// 折算；与 evidence.capital→notional→max_invest_usd 现有链并存（帽取其
// 小）。active 段：f_active 键在→Eff=裁后投额（只缩不放）∨Reject=
// 帽<1 层=不拉起（量表行已落；键缺=照旧）。
package okxgrid

import (
	"context"
	"fmt"

	"o/internal/portfolio/riskcap"
)

// launchEvidence 拉起判词证据载荷（run.go launchGate 匿名结构提升具名——
// capLaunchInv 入参同型化）。
type launchEvidence struct {
	BandLo     float64 `json:"band_lo"`
	BandHi     float64 `json:"band_hi"`
	NLines     int     `json:"n_lines"`
	Capital    float64 `json:"capital"`
	LineNotion float64 `json:"line_notional_usd"`
}

// capLaunchInv 拉起投入帽评估——active 段:键在→Eff=裁后投额(只缩不放)
// ∨Reject=帽<1 层不拉起;键缺=照旧。量表行 sid=strategy=#N。
func (r *Runner) capLaunchInv(ctx context.Context, sid int64, inst string, inv float64, ev launchEvidence) riskcap.Out {
	uNot := ev.LineNotion
	if uNot <= 0 && ev.NLines > 0 {
		uNot = inv / float64(ev.NLines)
	}
	return riskcap.New(r.pool, r.cfg.GetFloat, r.cfg.Get).Eval(ctx, riskcap.In{
		Fam: "grid_spot", Inst: inst, Venue: "okx",
		SID: fmt.Sprintf("strategy=#%d", sid), Want: inv, UNot: uNot, Active: true,
	})
}
