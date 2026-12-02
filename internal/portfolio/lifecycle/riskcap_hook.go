// riskcap_hook.go —— lifecycle 帽评估挂点（O-54613 B2）：
// admitProposals mn 算点统一进 Eval——paper/fasttrack 同径。dry 反事实
// 拍 225 行判读零误伤（spec 先行闸过）→Active=true 生效段：帽只缩不放。
package lifecycle

import (
	"context"
	"fmt"

	"o/internal/portfolio/riskcap"
)

// riskcapGate 提案 mint 决策点帽评估——Active=true 生效段：
// f_active 键在→Eff=裁后名义（只缩不放）∨Reject=拒开（量表行已落）;
// 键缺/鲜窗/nav 陈=Eff=Want 原样+如实态行。s sid=proposal=#N 载
// isFT 位（fasttrack 小仓与 paper 平名义同一算点不同 sizing 源）。
func (r *Runner) riskcapGate(ctx context.Context, x admitProp, mn float64, isFT bool) riskcap.Out {
	return riskcap.New(r.pool, r.cfg.GetFloat, r.cfg.Get).Eval(ctx, riskcap.In{
		Fam: x.tmpl, Inst: x.inst, Venue: x.venue, Dir: x.dir,
		SID:  fmt.Sprintf("proposal=#%d ft=%v", x.id, isFT),
		Want: mn, Active: true,
	})
}
