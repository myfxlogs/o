// guardkill.go —— O-70650 死亡循环闸（spec③）：同一策略被 guard 杀仓后，
// 重开前须验证环境已变否则禁重开——防空转烧手续费（实证：#293-295
// 收租仓 <15min 三连 delta_drift 处决，每轮开平 ~手续费，10 轮≈仓
// 本金 10%）。
//
// 「环境已变」证据链=双层：①冷却窗——lifecycle.guard_kill_cooldown_s
//
//	（缺省 28800s=8h=一个 funding 结算窗：收租族环境变量=资金费率，
//	新结算窗落地=环境客观已变的最小证据单位；窗内同环境重开=判据面
//	无新证据的空转）；②窗满后入场判词链全过（entryCondition/
//	lifetimeOK/breakevenOK/cellGate/shapeGate——开仓点市场环境重验
//	本就逐闸执行，本闸只管「杀后冷静期」不替判）。
//
// 触发域=fin_guard_close.trigger_kind 非空且仓已 closed 的最近一次
// guard 杀（close_failed/orphaned 滞留非杀不计——仓还在无重开面）；
// 无杀史=直通零成本。读败=fail-closed 拒开（同池读面整体败时他闸
// 同死，独拒无增量风险）。
package lifecycle

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// guardKillCooldownOK 死亡循环闸：策略名下最近 guard 杀仓冷却窗内=false。
func (r *Runner) guardKillCooldownOK(ctx context.Context, strategyRef int64) bool {
	var killedAt time.Time
	var trig string
	err := r.pool.QueryRow(ctx, `SELECT p.closed_at, gc.trigger_kind
		FROM fin_guard_close gc JOIN fin_position p ON p.id=gc.position_id
		WHERE p.strategy_ref=$1 AND p.state='closed'
		  AND gc.trigger_kind IS NOT NULL AND gc.trigger_kind<>''
		ORDER BY p.closed_at DESC LIMIT 1`, strategyRef).Scan(&killedAt, &trig)
	if errors.Is(err, pgx.ErrNoRows) {
		return true // 无杀史=直通零成本
	}
	if err != nil {
		return false // 读败=fail-closed 拒开（guard 闸同池径——环境证据取不
		// 到时禁重开，防「读败面=绕过面」）
	}
	cd := 28800.0 // 缺省 8h=一个 funding 结算窗
	if v, err := r.cfg.GetFloat("lifecycle.guard_kill_cooldown_s"); err == nil && v > 0 {
		cd = v
	}
	return time.Since(killedAt) >= time.Duration(cd*float64(time.Second))
}
