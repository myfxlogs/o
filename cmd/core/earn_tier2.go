// earn_tier2.go —— O-70470 tier2 收益层开仓缝装配（自 main.go 拆出——
// 棘轮 300 行顶线）：dcdexec.Open 全链复用（quote→riskcap+Gate→
// fin_execution→摆渡→trade→order-status→position 同事务）；
// strategy_ref=fin_strategy 伞行 id（earn 域解析注入 spec——
// Gate.Check 要非零∧敞口 JOIN 键，复审驳回实证哨兵 0 恒拒）。
package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/earn"
	"o/internal/risk"
	"o/internal/trading/dcdexec"
)

// wireEarnTier2 挂 tier2 开仓缝（mutating 凭据域内调用——okcli/riskGate
// 就位后；ro 只读面不挂=零凭据占位不触网同律）。venue 面=dcdexec.Venue
// 接口注入（产线=*okxexec.Client，桩测=stubDcdVenue——复审要件：
// 真实 Gate 集成桩可达本缝）。
func wireEarnTier2(w *earn.Worker, pool *pgxpool.Pool, gate *risk.Gate, cli dcdexec.Venue) {
	w.AttachTier2Open(func(ctx context.Context, s earn.Tier2Spec) (int64, error) {
		return dcdexec.Open(ctx, dcdexec.Deps{Pool: pool, Gate: gate, Redeem: w.RedeemToTrading}, cli,
			dcdexec.Spec{StrategyRef: s.StrategyRef, Venue: "okx", InstID: s.ProductID,
				Direction: s.Direction, Template: s.Template, NotionalUSD: s.NotionalUSD,
				NotionalSz: s.NotionalSz}) // O-70630：BTC 臂币本位名义透传（空=USDT 旧径）
	})
}
