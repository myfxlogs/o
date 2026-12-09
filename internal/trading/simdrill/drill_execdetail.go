package simdrill

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// execRejectDetail 执行败明细装配（O-71130 spec②——detail 须载
// venue_err_code/msg、leg_no、inst、clOrdId 或 execution_id）：exec 行
// 已立（execID>0）→腿行一等拒因逐腿列出；execID=0=前置拒（令牌/
// live_switch/hedge_band/exec 行写败）只载 err 原文+分型标注。腿拒码
// 读败降级不吞 err 本体（fail-closed 只减可读性不减事实）。
func execRejectDetail(ctx context.Context, pool *pgxpool.Pool, execID int64, err error) string {
	if execID <= 0 {
		return err.Error() + "（exec 行未立——前置拒/机械面，非 venue 腿拒）"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "exec=#%d %v", execID, err)
	rows, qerr := pool.Query(ctx, `SELECT leg_no, inst_id, state,
		COALESCE(cl_ord_id,''), COALESCE(venue_err_code,''), COALESCE(venue_err_msg,'')
		FROM fin_order_leg WHERE execution_id=$1 ORDER BY leg_no`, execID)
	if qerr != nil {
		b.WriteString(fmt.Sprintf("（腿拒码读败: %v）", qerr))
		return b.String()
	}
	defer rows.Close()
	for rows.Next() {
		var no int
		var instID, state, cid, vc, vm string
		if rows.Scan(&no, &instID, &state, &cid, &vc, &vm) != nil {
			continue
		}
		fmt.Fprintf(&b, " | leg%d %s state=%s clOrdId=%s venue_err=%s:%s",
			no, instID, state, cid, vc, vm)
	}
	return b.String()
}

// closeExecIDOf 平仓 exec 行 id（演习 ephemeral 策略专属——close intent 建
// 的 exec 行=id 最大者，演练证据链）。
func closeExecIDOf(ctx context.Context, pool *pgxpool.Pool, drillStrat int64) int64 {
	var id int64
	_ = pool.QueryRow(ctx, `SELECT id FROM fin_execution WHERE strategy_ref=$1
		ORDER BY id DESC LIMIT 1`, drillStrat).Scan(&id)
	return id
}
