// ladderexec_opencap.go —— 规模阶梯帽 opener 消费面（工单O-70510
// C2——「执行面读点=opener min 帽链第三 cap」spec 钦定）。
// ladder.cap.<fam>.usd=族级仓位上限（ladderExecBeat DMSet 唯一写
// 径产物）；gate.kill.<fam>=retired 档停开仓闸（与 cap=0 双闸冗余
// ——kill 先判语义闸、cap 兜底值闸）。
// 读径=app_config 直读（pool——非 cfg 快照：帽收紧写后秒级生效
// 无快照滞后窗，钱径保守向）。键缺=无约束让位（阶梯未管族不株连
// 既有帽链）；读败=fail-closed 拒开（帽面不可知不放大）。
package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ladderOpenCap 族级阶梯帽——(usd, why, err)。
// why=""=键全缺无约束；"gate_kill"=retired 闸硬停；"cap"=帽值约束
// （含 0——dormant/paper 档停开仓合法值由调用侧显式拒因）。
func ladderOpenCap(ctx context.Context, pool *pgxpool.Pool, famKey string) (float64, string, error) {
	if pool == nil {
		return 0, "", nil // 无池=无账本——桩测旧形让位
	}
	var capV *float64
	var kill bool
	err := pool.QueryRow(ctx, `SELECT
		(SELECT (value#>>'{}')::float8 FROM app_config WHERE key=$1),
		EXISTS(SELECT 1 FROM app_config WHERE key=$2 AND value#>>'{}'='true')`,
		"ladder.cap."+famKey+".usd", "gate.kill."+famKey).Scan(&capV, &kill)
	if err != nil {
		return 0, "", err
	}
	if kill {
		return 0, "gate_kill", nil
	}
	if capV != nil {
		return *capV, "cap", nil
	}
	return 0, "", nil
}

// ladderFamKey strat 族机读键——ladder.cap/st/kill 键域同源
// （template_ref→strat:<tmpl>——evlSubjects 枚举行同词表）。
func ladderFamKey(templateRef string) string {
	return "strat:" + templateRef
}

// ladderCapNotional 族级阶梯帽并入 min 帽链——第三 cap（spec 钦定
// 「opener min 帽链第三 cap」）。kill/cap≤0 显式拒（拒因可溯非
// 泛型 notional≤0）；帽值正常→min 取小；键缺让位；读败
// fail-closed。
func (h hedgeOpener) ladderCapNotional(ctx context.Context, templateRef string, notional float64) (float64, error) {
	lusd, lwhy, err := ladderOpenCap(ctx, h.pool, ladderFamKey(templateRef))
	if err != nil {
		return 0, fmt.Errorf("ladder 帽探测 fail-closed: %w", err)
	}
	switch lwhy {
	case "gate_kill":
		return 0, fmt.Errorf("ladder gate.kill.strat:%s=true（retired 档）停开仓", templateRef)
	case "cap":
		if lusd <= 0 {
			return 0, fmt.Errorf("ladder.cap.strat:%s.usd=%.2f≤0 拒开（dormant/paper 档停开仓）",
				templateRef, lusd)
		}
		return min(notional, lusd), nil
	}
	return notional, nil
}
