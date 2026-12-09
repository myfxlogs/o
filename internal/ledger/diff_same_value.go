package ledger

// diff_same_value.go —— O-70820 同值差 24h 一火闸（与 noiseFloor 滞回
// 正交——滞回管「销案后带内振荡」、本闸管「处置后同值复火」，OKB
// $24.90 连发实证案）。

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"time"
)

// sameValueWindow 同值差复火闸窗（O-70820——同值±1% 24h 内只升一次；
// 值较上次已火幅度变化>1%=新信息照火，静态疤/缓漂噪音绝迹）。
const sameValueWindow = 24 * time.Hour

// sameValueSuppress 同值差复火闸：本 scope 24h 内最近一次已火升件
// 机读幅度为参照——|本次−参照| ≤ 参照×1% = 同值复火压火=true。
// 参照=最近 parseable 史行（未火行不落 ops_event——中间值天然不参
// 与，缓漂累计超 1% 即越闸照火=疤消散过程可见）。读败/零史行/全解
// 析败=false fail-open 照火（压火闸失灵方向=多报非漏报）。
func (r *Runner) sameValueSuppress(ctx context.Context, scope string, diffUSD float64) bool {
	rows, err := r.pool.Query(ctx, `SELECT note FROM ops_event
		WHERE esc_class='对账' AND esc_scope=$1 AND ts > now() - $2::interval
		ORDER BY id DESC LIMIT 5`, scope,
		fmt.Sprintf("%d seconds", int64(sameValueWindow/time.Second)))
	if err != nil {
		log.Printf("WARN [ledger] 同值闸史行读败 %s——fail-open 照火: %v", scope, err)
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			continue
		}
		m := noiseFloorAmtRx.FindStringSubmatch(n)
		if len(m) != 2 {
			continue
		}
		prev, perr := strconv.ParseFloat(m[1], 64)
		if perr != nil || prev <= 0 {
			continue
		}
		return math.Abs(diffUSD-prev) <= prev*0.01
	}
	return false
}
