package main

import (
	"context"

	"o/internal/research/eventcal"
)

// eventCalCheck 事件历感知细胞挂点（O-60840①——宏观历/代币化股票历
// 信息档信号行；纯感知零交易零升件，内部 30min 自节流）。
func (c coreService) eventCalCheck(ctx context.Context, det *eventcal.Detector) {
	det.Scan(ctx)
}
