// riskcap_hook.go —— lifecycle 帽评估挂点（O-54613 B2 dry-run 段）：
// admitProposals mn 算点统一进 Eval——paper/fasttrack 同径，Active=false
// 只记不裁（反事实对照拍先行闸：≥3 拍量表行判读后才准开 active 段）。
package lifecycle

import (
	"context"
	"fmt"

	"o/internal/portfolio/riskcap"
)

// riskcapDry 提案 mint 决策点 dry-run 帽评估——量表行 sid=proposal=#N
// 载 isFT 位（fasttrack 小仓与 paper 平名义同一算点不同 sizing 源）。
func (r *Runner) riskcapDry(ctx context.Context, x admitProp, mn float64, isFT bool) {
	riskcap.New(r.pool, r.cfg.GetFloat, r.cfg.Get).Eval(ctx, riskcap.In{
		Fam: x.tmpl, Inst: x.inst, Venue: x.venue, Dir: x.dir,
		SID:  fmt.Sprintf("proposal=#%d ft=%v", x.id, isFT),
		Want: mn,
	})
}
