// ladder.go —— 规模阶梯判决环输入面（工单O-70510 C2——「网格加减仓
// 判决环收编同一阶梯语义」）。
//
//	档=tier：evidence_ladder 末帧 sug= 段机读（evladder.ParseSegs
//	  正本——cmd/core 与本包同消费禁第二副本）；帧缺/超龄/族缺段
//	  →tier=-1=无证据 fail-closed（判加永不放大方向）。
//	闸=kill：app_config gate.kill.bot:<ven>:<inst> 直读（retired
//	  档停开仓——ladderExecBeat DMSet 唯一写径产物；配置即真源
//	  无帧龄概念）。
//	帽=cap：app_config ladder.cap.bot:<ven>:<inst>.usd 直读
//	  （族级仓位上限——判加头寸余量判据原料；键缺=无约束让位）。
package okxgrid

import (
	"context"
	"strconv"
	"strings"
	"time"

	"o/internal/portfolio/evladder"
)

// ladderTierStaleH 阶梯帧龄界——evidence_ladder 拍节 20h 心跳+指纹
// 驱动，48h 双倍余量；超龄=证据陈 tier 全 -1（判加 fail-closed）。
const ladderTierStaleH = 48.0

// lxTiers 最新 evidence_ladder 帧→fam→sug 档序数。
// 帧缺/读败/超龄→空图+fresh=false（调用侧 tier=-1 语义）。
func (r *Runner) lxTiers(ctx context.Context) (map[string]int, bool) {
	var note string
	var ts time.Time
	if err := r.pool.QueryRow(ctx, `SELECT note,ts FROM ops_event
		WHERE event='量表' AND ticket='evidence_ladder'
		ORDER BY id DESC LIMIT 1`).Scan(&note, &ts); err != nil {
		return nil, false
	}
	if time.Since(ts) > ladderTierStaleH*time.Hour {
		return nil, false
	}
	out := map[string]int{}
	for fam, kv := range evladder.ParseSegs(note) {
		if rank := evladder.TierRank(kv["sug"]); rank >= 0 {
			out[fam] = rank
		}
	}
	return out, true
}

// lxBotGate bot 族执行面闸批读——gate.kill.bot:%+ladder.cap.bot:%
// .usd 两前缀一扫（app_config 直读=配置即真源无快照滞后）。
type lxBotGate struct {
	kill   bool
	capUSD float64
	hasCap bool
}

func (r *Runner) lxBotGates(ctx context.Context) (map[string]lxBotGate, error) {
	rows, err := r.pool.Query(ctx, `SELECT key, value#>>'{}' FROM app_config
		WHERE key LIKE 'gate.kill.bot:%' OR key LIKE 'ladder.cap.bot:%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]lxBotGate{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		switch {
		case strings.HasPrefix(k, "gate.kill.bot:"):
			if v == "true" || v == "\"true\"" {
				fam := strings.TrimPrefix(k, "gate.kill.")
				g := out[fam]
				g.kill = true
				out[fam] = g
			}
		case strings.HasPrefix(k, "ladder.cap.bot:") && strings.HasSuffix(k, ".usd"):
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				fam := strings.TrimSuffix(strings.TrimPrefix(k, "ladder.cap."), ".usd")
				g := out[fam]
				g.capUSD, g.hasCap = f, true
				out[fam] = g
			}
		}
	}
	return out, rows.Err()
}

// lxFamOf bot 实体→阶梯族键（evlSubjects 枚举行同词表 bot:<ven>:<inst>）。
func lxFamOf(venue, inst string) string {
	return "bot:" + venue + ":" + inst
}

// lxTierName 档序数→机读名（判例载源用——evladder.TierName 正本）。
func lxTierName(rank int) string {
	if rank < 0 {
		return "none"
	}
	return evladder.TierName(rank)
}

// lxKillOverride 阶梯退役闸压判词——kill 真且现判非安全件
// （vStop/vBandStop 已是停）→改判 vStop；返 (kind, overridden)。
// 安全件直通不重复覆盖（破带急停/亏损判平优先级高于阶梯闸）。
func lxKillOverride(k verdictKind, kill bool) (verdictKind, bool) {
	if kill && k != vStop && k != vBandStop {
		return vStop, true
	}
	return k, false
}

// lxScaleOK 判加阶梯闸——tier≥minTier（-1 无证据 fail-closed 永不
// 放大）∧ inst 实配+新增≤capUSD（cap 缺席=无约束让位）。
func lxScaleOK(tier, minTier int, instInv, scaleSize, capUSD float64, capOK bool) bool {
	if tier < minTier {
		return false
	}
	return !capOK || instInv+scaleSize <= capUSD+0.005
}
