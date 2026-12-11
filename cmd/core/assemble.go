// assemble.go —— coreService 装配根（T-0170：一处装配两处消费
// ——CoreService 挂载与 NAV 日拍闭包同源，live 读件不重复造）。
// 自 service.go 拆出（O-100003 棘轮——perfnavReads 注入增量撑线）。
package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/gen/dashboardv1"
	"o/internal/platform/config"
	"o/internal/trading/okxexec"
)

// assemble 复盘域读面单例装配（T-0170：coreService 一处装配两处消费——
// CoreService 挂载与 NAV 日拍闭包同源，live 读件不重复造）。
func assemble(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	fundingLive func(context.Context) (map[string]float64, error),
	earnLive func(context.Context) (map[string]float64, error),
	mt5Live func(context.Context) ([]mt5Acct, error),
	dcdLive func(context.Context) ([]okxexec.DcdOrder, error),
	posLive func(context.Context) ([]okxexec.Position, error),
	binanceLive func(context.Context) (map[string]float64, error),
	trxW *trxWiring,
	md *mdStats, idxPx func(context.Context, string) (float64, time.Time, error),
	perfnavReads *perfnavReads) (coreService, func(context.Context) (map[string]float64, error)) {
	ccyIdxPx.Store(idxPx)          // O-41395 件① index 价件注入（nil→absent 桩=DB-only 现语义）
	go valuationCcyBeat(ctx, pool) // O-41395 件②估值需求币发布器
	if binanceLive != nil {
		go binanceLedgerBeat(ctx, pool)
	} // O-47514 挖矿簿记独立拍（REST 面 venue 隔离不挂 OKX 帧；nil=测试径零拍）
	go btcDispBeat(ctx, pool, cfg, binanceLive) // O-49274 挖矿BTC比价面拍（只读+量表行——裁定前零处置腿）
	svc := coreService{pool: pool, cfg: cfg, fundingLive: fundingLive, earnLive: earnLive, mt5Live: mt5Live,
		dcdLive: dcdLive, posLive: posLive, binanceLive: binanceLive, trx: trxW, md: md,
		perfnavReads: perfnavReads}
	return svc, func(ctx context.Context) (map[string]float64, error) {
		o := &dashboardv1.OverviewResponse{}
		svc.moneyRows(ctx, o)
		return navBy(o) // 完备性闸+按币聚合——nav_gate.go（行棘轮拆件）
	}
}
