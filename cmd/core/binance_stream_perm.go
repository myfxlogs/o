// binance_stream_perm.go —— Binance 用户流权限探针件（棘轮拆分）。
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/condreq"
	"o/internal/trading/binanceexec"
)

// binancePermProbe 修法0 权限探针（验收①）：apiRestrictions 九宫格
// 落 ops_event 行；enableSpotAndMarginTrading≠true→condreq 请业主
// 开权限+return false 全让位。读败=保守让位（err 上抛不误判权限）。
func binancePermProbe(ctx context.Context, pool *pgxpool.Pool, cli *binanceexec.Client) bool {
	m, err := cli.APIPermissions(ctx)
	if err != nil {
		log.Printf("[binance-stream] apiRestrictions 读败（让位待下拍）: %v", err)
		return false
	}
	spot, _ := m["enableSpotAndMarginTrading"].(bool)
	note := fmt.Sprintf("binance apiRestrictions: spotMargin=%v withdrawals=%v universalTransfer=%v ipRestrict=%v",
		spot, m["enableWithdrawals"], m["permitsUniversalTransfer"], m["ipRestrict"])
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','权限探针','O-50205',$1)`, note); err != nil {
		log.Printf("[binance-stream] 权限探针行落账败: %v", err)
	}
	if !spot {
		if err := condreq.Request(ctx, pool, "permission", "binance", "dci",
			`{"ask":"enableSpotAndMarginTrading=false——DCI 申购写径物理前提缺席，请业主 App 开 spot&margin 交易权限（ withdrawals 恒关不动）"}`); err != nil {
			log.Printf("[binance-stream] condreq 落账败: %v", err)
		}
		return false
	}
	return true
}
