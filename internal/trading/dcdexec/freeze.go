package dcdexec

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
)

// freeze.go —— exec.open_freeze 模板级增量开仓冻结闸（O-99830 CTO
// 2026-12-10 02:38 裁定②+03:08 阻断返修：dcdexec.Open/tier2 装配缝
// 同效生效——hedgeOpener.preExecReverify ⓪ 同键同语义，Open 仅开仓
// 径平仓不受影响；**名单形=逗号分隔字符串**——DMSet 标量闸只收
// 数字/布尔/字符串三形，jsonb 数组结构性拒，CTO 实证；缺/坏/读败
// =不冻 fail-open——冻结是 opt-in 急闸，键缺席不得全线停摆；变更
// 走 dmconfig app_config+ops_event 参数行=可审计面）。pool 直读
// app_config=最小硬闸（不引 config.Client 快照面——解析走
// config.ParseStringList 单源双形：数组宽容读/逗号字符串
// dmconfig 可写形；app_config 与台账同库——读败≈系统性 outage
// 后续查询同败，fail-open 不添新停摆面）。

// openFreezeHit spec.Template 命中 exec.open_freeze 名单=true。
func openFreezeHit(ctx context.Context, pool *pgxpool.Pool, tmpl string) bool {
	var raw []byte
	if err := pool.QueryRow(ctx,
		`SELECT value FROM app_config WHERE key='exec.open_freeze'`).Scan(&raw); err != nil {
		return false // 键缺=不冻；读败=同上 fail-open（下游台账查询同面）
	}
	for _, t := range config.ParseStringList(raw) {
		if t == tmpl {
			return true
		}
	}
	return false
}
