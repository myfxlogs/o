package ledger

// diff_noise_floor.go —— O-53413 噪声滞回闸（自 diff_brief.go 拆出——
// check-lines 棘轮基线：suppression 层独立件，同 diff_same_value.go 先例）。

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"time"
)

// noiseFloor 滞回参（O-53413——常数钉：窗 72h/边 1.2/史行上限 50。
// 窗与 dedupWindow 独立——滞回消费销案后史行，去重只管未销）。
const (
	noiseFloorWindow  = 72 * time.Hour
	noiseFloorMargin  = 1.2
	noiseFloorMaxRows = 50
)

var noiseFloorAmtRx = regexp.MustCompile(`账实差 \$([0-9]+(?:\.[0-9]+)?)`)

// noiseFloorSuppress 噪声滞回判：同 scope trailing 窗升件史行机读幅度
// 峰值成带——本次 diffUSD ≤ 带峰×滞回边=true（压火）。**双侧噪声顶
// （tol×10）界**（产线实证洞：史行含 $43837 幻腿风暴峰/$512 rebase
// 差——裸峰值成带会把 $52k 以下一切真差压死=visibility 灾难）：额超
// 顶的史行不带入带（大额史=真事件非噪声源），本次额超顶恒照火（大额
// 差=真信号无可压）。读败/零史行/全解析败=false（fail-open——压火闸
// 失灵方向=多报非漏报）。
func (r *Runner) noiseFloorSuppress(ctx context.Context, scope string, diffUSD, tol float64) bool {
	ceiling := tol * 10
	if diffUSD > ceiling {
		return false // 大额差恒照火——滞回是噪声底机制非信号阻尼
	}
	rows, err := r.pool.Query(ctx, `SELECT note FROM ops_event
		WHERE esc_class='对账' AND esc_scope=$1 AND ts > now() - $2::interval
		ORDER BY id DESC LIMIT $3`, scope,
		fmt.Sprintf("%d seconds", int64(noiseFloorWindow/time.Second)), noiseFloorMaxRows)
	if err != nil {
		log.Printf("WARN [ledger] 噪声滞回史行读败 %s——fail-open 照火: %v", scope, err)
		return false
	}
	defer rows.Close()
	var peak float64
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			continue
		}
		if m := noiseFloorAmtRx.FindStringSubmatch(n); len(m) == 2 {
			if v, perr := strconv.ParseFloat(m[1], 64); perr == nil && v <= ceiling && v > peak {
				peak = v
			}
		}
	}
	if peak <= 0 {
		return false // 零史行/零解析/史皆大额——无带可滞
	}
	return diffUSD <= peak*noiseFloorMargin
}
