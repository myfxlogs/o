package dcdexec

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// freeze.go —— exec.open_freeze 模板级增量开仓冻结闸（O-99830 CTO
// 2026-12-10 02:38 裁定②：dcdexec.Open/tier2 装配缝同效生效——
// hedgeOpener.preExecReverify ⓪ 同键同语义，Open 仅开仓径平仓
// 不受影响；名单缺/坏/读败=不冻 fail-open——冻结是 opt-in 急闸，
// 键缺席不得全线停摆；变更走 dmconfig app_config+ops_event 参数行
// =可审计面）。pool 直读 app_config=最小硬闸（dcd 域不引
// platform/config 客户端防依赖膨胀；app_config 与台账同库——读败
// ≈系统性 outage 后续查询同败，fail-open 不添新停摆面）。

// openFreezeHit spec.Template 命中 exec.open_freeze 名单=true。
func openFreezeHit(ctx context.Context, pool *pgxpool.Pool, tmpl string) bool {
	var raw []byte
	if err := pool.QueryRow(ctx,
		`SELECT value FROM app_config WHERE key='exec.open_freeze'`).Scan(&raw); err != nil {
		return false // 键缺=不冻；读败=同上 fail-open（下游台账查询同面）
	}
	var list []string
	if json.Unmarshal(raw, &list) != nil {
		return false // 坏 JSON=不冻（名单形结构性校验归 dmwrite 闸）
	}
	for _, t := range list {
		if strings.TrimSpace(t) == tmpl {
			return true
		}
	}
	return false
}
