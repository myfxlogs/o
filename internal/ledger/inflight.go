// inflight.go —— O-100017 在修登记册消费面+owner 告警三闸阈值立法
// （告警失忆根修——DOGE 295.4/$13.89 实证：差裁定散文判词在案+修票在飞，
// diff 告警链零消费照发业主=「知道却装失忆」）。
//
// 阈值立法单点（spec③）：实质性/请示档数字=D-0050 资产处置章法v1 同套
// ——$1=机器自由核销档界（<$1 非实质不渡海）、$50=事前请示档界（>$50 无
// 需外部移动佐证亦属业主可行动面）。多处引用禁散写阈值字面量。
package ledger

import (
	"context"
	"fmt"
	"log"
)

const (
	// alertMaterialFloorUSD 实质性下限——D-0050「<$1 机器自由核销」档界：
	// 差额低于此=尘级非实质，owner 面三闸第一闸（实质性）不过即不渡海。
	alertMaterialFloorUSD = 1.0
	// alertOwnerTierUSD 业主请示档界——D-0050「>$50 事前请示」档界：
	// 超此额的未明差=章法请示事件本身=业主可行动面成立（第三闸或径）。
	alertOwnerTierUSD = 50.0
	// inflightAmtBand 登记额容差带——同一差额随价漂/重估抖动，±25%
	// 或 $1 底取大者；越带=新信息非同差，告警照火（不弱化真阳）。
	inflightAmtBand     = 0.25
	inflightAmtFloorUSD = 1.0
)

// inflightHit 在修登记册命中判（scope=venue+ccy 复合键——告警 scope
// ledger_diff_<venue>_<ccy> 同源；金额带容差防价漂误配）。返回命中行
// ticket_ref 供日志/审计。读败=false fail-open 照火（压火闸失灵方向
// =多报非漏报，同 noiseFloorSuppress 判例）。
func (r *Runner) inflightHit(ctx context.Context, venue, ccy string, diffUSD float64) (string, bool) {
	rows, err := r.pool.Query(ctx, `SELECT ticket_ref, amount_usd FROM fin_inflight_fix
		WHERE state='active' AND expires_at>now()
		  AND lower(venue)=lower($1) AND upper(ccy)=upper($2)
		ORDER BY id DESC LIMIT 8`, venue, ccy)
	if err != nil {
		log.Printf("WARN [ledger] 在修册读败 %s/%s——fail-open 照火: %v", venue, ccy, err)
		return "", false
	}
	defer rows.Close()
	for rows.Next() {
		var ticket string
		var amt float64
		if err := rows.Scan(&ticket, &amt); err != nil {
			continue
		}
		// 金额带判：登记 amt=0（无价币/未载额）=scope 命中即抑；
		// 双方有额=带内同差抑、越带新信息照火。
		if amt <= 0 || diffUSD <= 0 {
			return ticket, true
		}
		band := amt * inflightAmtBand
		if band < inflightAmtFloorUSD {
			band = inflightAmtFloorUSD
		}
		d := diffUSD - amt
		if d < 0 {
			d = -d
		}
		if d <= band {
			return ticket, true
		}
	}
	return "", false
}

// ownerAlertGate owner 面三闸判（spec②——未知原因∧实质性∧业主可行动，
// 三缺即不渡海）：
//   - 未知原因：在修册未命中（inflight=false）
//   - 实质性：diffUSD ≥ alertMaterialFloorUSD（D-0050 $1 档界）
//   - 业主可行动：24h 出入金在账（外部移动嫌疑=业主可核）∨
//     diffUSD > alertOwnerTierUSD（D-0050 $50 请示档=章法即业主面）
//
// external=diffExternal24h 预查值（调用侧单次查询复用）。
// 返回 (渡海与否, 理由串——日志用)。
func ownerAlertGate(diffUSD float64, inflightTicket string, inflight, external bool) (bool, string) {
	if inflight {
		return false, fmt.Sprintf("在修册在册 ticket=%s——裁定+修票在飞不渡海", inflightTicket)
	}
	if diffUSD < alertMaterialFloorUSD {
		return false, fmt.Sprintf("差额 $%.2f<$%.0f 尘级非实质——机器定性域不渡海",
			diffUSD, alertMaterialFloorUSD)
	}
	if external {
		return true, "24h出入金在账——外部移动嫌疑业主可核"
	}
	if diffUSD > alertOwnerTierUSD {
		return true, fmt.Sprintf("差额 $%.2f>$%.0f 请示档——章法即业主面", diffUSD, alertOwnerTierUSD)
	}
	return false, fmt.Sprintf("无外部移动佐证且 $%.2f≤$%.0f 请示档——机器定性域不渡海",
		diffUSD, alertOwnerTierUSD)
}

// diffExternal24h 24h 出入金标识（owner 三闸「业主可行动」原料——
// fin_cashflow deposit/withdraw 在账=外部移动嫌疑；与 diffBriefText
// 同口径同窗）。读败=false（保守向：不臆造外部移动）。
func (r *Runner) diffExternal24h(ctx context.Context, acct, ccy string) bool {
	var depo, wdr float64
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(sum(amount) FILTER (WHERE kind='deposit'),0),
		COALESCE(-sum(amount) FILTER (WHERE kind='withdraw'),0) FROM fin_cashflow
		WHERE account_id=$1 AND ccy=$2 AND ts>now()-interval '24 hours'`,
		acct, ccy).Scan(&depo, &wdr); err != nil {
		log.Printf("WARN [ledger] 出入金标识读败 %s/%s——按无外部移动: %v", acct, ccy, err)
		return false
	}
	return depo > 0 || wdr > 0
}
