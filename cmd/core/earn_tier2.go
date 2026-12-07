// earn_tier2.go —— O-70470 tier2 收益层开仓缝装配（自 main.go 拆出——
// 棘轮 300 行顶线）：dcdexec.Open 全链复用（quote→riskcap+Gate→
// fin_execution→摆渡→trade→order-status→position 同事务）；
// strategy_ref=0 备付哨兵域与 lifecycle 策略仓隔离。
package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/earn"
	"o/internal/risk"
	"o/internal/trading/dcdexec"
	"o/internal/trading/okxexec"
)

// wireEarnTier2 挂 tier2 开仓缝（mutating 凭据域内调用——okcli/riskGate
// 就位后；ro 只读面不挂=零凭据占位不触网同律）。
func wireEarnTier2(w *earn.Worker, pool *pgxpool.Pool, gate *risk.Gate, cli *okxexec.Client) {
	w.AttachTier2Open(func(ctx context.Context, s earn.Tier2Spec) (int64, error) {
		return dcdexec.Open(ctx, dcdexec.Deps{Pool: pool, Gate: gate, Redeem: w.RedeemToTrading}, cli,
			dcdexec.Spec{StrategyRef: earn.Tier2StrategyRef, Venue: "okx", InstID: s.ProductID,
				Direction: s.Direction, Template: s.Template, NotionalUSD: s.NotionalUSD})
	})
}
