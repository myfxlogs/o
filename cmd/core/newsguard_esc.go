package main

import (
	"context"

	"o/internal/research/newsguard"
)

// newsGuardCheck 防御新闻探针挂点（O-60840②——RSS 黑名单机械过滤，
// 黑天鹅级升件/其余信息档；纯感知零交易，内部 10min 自节流）。
func (c coreService) newsGuardCheck(ctx context.Context, det *newsguard.Detector) {
	det.Scan(ctx)
}
