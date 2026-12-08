package dcdexec

// transit_hold.go —— O-70660 在途划转挂账写入件（自 dcdexec.go 拆出——
// 棘轮 300 行顶线）。

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
)

// holdTransit O-70660 在途划转挂账（fin_transit_hold）——币量本位
// NAV 权益读面回加源：划转受理→对端落账间三分量非原子读瞬盲结构性
// 归零（2026-12-08 摆渡 $450 假柱处决 5 仓实证）。TTL 自过期+写入方顺带清场（until<now()-1d 摊销 DELETE）——
// 漏挂=漏判向非误杀向（O-70650 同哲学）。
func holdTransit(ctx context.Context, pool *pgxpool.Pool, ccy string, amt float64, note string) {
	if pool == nil || amt <= 0 {
		return
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_transit_hold(ccy,amt,until,note)
		VALUES($1,$2,now()+interval '120 seconds',$3)`, ccy, amt, note); err != nil {
		log.Printf("WARN [dcdexec] 在途挂账写败 %s %.4f: %v", ccy, amt, err)
		return
	}
	// 终态径（fin_surface_lifecycle 登记）：过期行顺带清场——低频
	// 划转摊销 DELETE，活窗行率=并发在途数≈个位。
	_, _ = pool.Exec(ctx, `DELETE FROM fin_transit_hold WHERE until < now()-interval '1 day'`)
}
