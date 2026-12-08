// notional.go —— 腿名义额量纲消歧读（T-0107 自 facts.go 拆件——行数棘轮）。
// O-70650：notionalNow 名义现价口径废——delta_drift 判据迁腿量基量差分
// （driftqty.go——价格/基差零入量）；本文件仅余 ctValOf 合约面值读件。
package guard

import "context"

// ctValOf 合约面值（cmd 注入件——缺件/读败/零值=false fail-closed）。
func (w *Warden) ctValOf(ctx context.Context, venue, inst string) (float64, bool) {
	if w.ctVal == nil {
		return 0, false
	}
	return w.ctVal(ctx, venue, inst)
}
