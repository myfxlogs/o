// residual_clear.go —— 杂币敞口只读检测面（O-71060：业主令永久下线
// 自动清杂币钱径——原自动市价清仓误卖对冲腿基币 OKB/SATS 破套致损；
// 本件现仅保留检出即案语义：文案=请业主人工核实/手动处理，零 venue
// 写、零 Place/Resolve/市价卖、零 decision/cashflow 留痕）。
package earn

import (
	"context"
	"fmt"
	"log"
)

// exposureEscalated 「杂币敞口」首检升件（检出即案，幂等同键节流：
// note 前缀 venue+ccy 为键，已有行不重落=周期复扫不连鸣）。
func (w *Worker) exposureEscalated(ctx context.Context, ccy string, amt, usd float64) {
	res, err := w.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		SELECT '配管','杂币敞口','T-0439',$1
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
			WHERE event='杂币敞口' AND note LIKE $2)`,
		fmt.Sprintf("%s %s 杂币敞口 %.8f≈$%.2f——白名单外未授权持仓首检升件（自动清仓径已下线 O-71060，请业主人工核实/手动处理）",
			w.venue, ccy, amt, usd),
		w.venue+" "+ccy+" %")
	if err != nil {
		w.rej.Inc("write_err")
		return
	}
	if res.RowsAffected() > 0 {
		w.rej.Inc("residual_exposure")
		w.al.Alert(ctx, "residual_exposure",
			fmt.Sprintf("%s 杂币敞口 %.8f≈$%.2f——白名单外未授权持仓，请业主人工核实/手动处理", ccy, amt, usd))
		log.Printf("[earn] 杂币敞口升件 %.8f %s（≈$%.2f）——请业主人工核实/手动处理", amt, ccy, usd)
	}
}
