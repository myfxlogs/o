// mktstruct_esc.go —— 市场结构探针 escLoop 挂点（O-60730——业主令
// 2026-12-03③ BTC -9.7% 25h 零升件根修）。检测/分层/幂等全在
// internal/research/mktstruct（canonical=docs/designs/market-structure-
// probe.md）；探胞=纯感知件，读败=fail-closed 本拍零事件让位不拖主拍。
package main

import (
	"context"
	"log"

	"o/internal/research/mktstruct"
)

// mktstructEscCheck 市场结构拍胞（escLoop 60s 同槽——三类事件：区间破位/
// 急速崩涨/量能异常→升件 market_structure{,_pos}）。
func (c coreService) mktstructEscCheck(ctx context.Context, det *mktstruct.Detector) {
	if err := det.Check(ctx); err != nil {
		log.Printf("[esc] mktstruct 拍让位: %v", err)
	}
}
