// fee_dust.go —— O-53334③ 费尘分级（工单#53306 定性：spot 费半数以
// 币本位计不在 USDT 费腿面——费粒度口径残差 $0.5~$2 为结构性噪声非
// 账病灶，每结算周期假升件噪声同族）。
//
// 判据（spec 钦定）：|残差|≤ledger.fee_dust_usd（缺省 $2）且全构成可
// 归因费粒度（残差≤24h venue bill 同币费腿Σ+容差）→量表行不升件；
// >阈或不可归因→照旧升件。不可归因面：费腿Σ读败/无价币残差/无量表
// 窗内重报——fail-closed 全走升件径不静默。
package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
)

// feeDustMax 费尘阈缺省 $2（app_config ledger.fee_dust_usd 可裁——
// 容差面外的独立键，业主域 recon_tol 不动）。
const feeDustMax = 2.0

// feeDustDowngrade 费尘分级判（alertLedgerDiff 升件前置闸——true=已
// 落量表行不升件）。残差 USD 口径：本位键=diffAmt 直读；非本位键=
// dout.usd 折价，无价=fail-closed 不降级（无美元数不猜阈）。
func (r *Runner) feeDustDowngrade(ctx context.Context, acct, venue, ccy string,
	diffAmt, tol, exempt float64, dout *diffOut) bool {
	resid := diffAmt
	if dout != nil {
		if !dout.priced {
			return false
		}
		resid = dout.usd
	}
	max := feeDustMax
	if r.cfg != nil {
		if v, err := r.cfg.GetFloat("ledger.fee_dust_usd"); err == nil && v > 0 {
			max = v
		}
	}
	if resid > max {
		return false
	}
	bound := r.feeDustBound(ctx, ccy)
	if resid > bound+tol {
		return false // 残差>费腿Σ=构成不可归因费粒度——照旧升件
	}
	// 量表行降级（1h 同 scope 去重防拍刷——侦测值留痕不刷屏；去重读
	// 败=行照落不误，量表非告警面无 fail-closed 责）。
	scope := fmt.Sprintf("%s|%s|%s", acct, venue, ccy)
	var dup bool
	_ = r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ops_event
		WHERE event='量表' AND ticket='ledger_fee_dust'
		AND note LIKE 'fd|'||$1||'|%' AND ts>now()-interval '1 hour')`,
		scope).Scan(&dup)
	if !dup {
		note, _ := json.Marshal(map[string]any{
			"acct": acct, "venue": venue, "ccy": ccy,
			"residual_usd": resid, "fee_bound": bound, "tol": tol,
			"exempt": exempt, "kind": "fee_dust"})
		if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event
			(seat,event,ticket,note) VALUES('探测席','量表','ledger_fee_dust',$1)`,
			fmt.Sprintf("fd|%s|%s", scope, note)); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] 费尘量表行写败 %s: %v", scope, err)
		}
	}
	r.rej.Inc("fee_dust")
	log.Printf("[ledger] 费尘降级 %s %s 残差≈$%.4f≤费腿Σ$%.4f（尘阈 $%.2f）——量表行不升件",
		acct, ccy, resid, bound, max)
	return true
}

// feeDustBound 费粒度归因界：24h 内 venue bill 同币费腿Σ折 USD——
// fin_venue_bill raw->>'feeCcy' 费币种字段（OKX 原生；binance 单无此
// 键自然不计）。非本位币×diffPx 折价；无价/读败=0 界（不可归因照升）。
func (r *Runner) feeDustBound(ctx context.Context, ccy string) float64 {
	var qty float64
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(sum(abs(fee)),0)
		FROM fin_venue_bill WHERE raw->>'feeCcy'=$1
		AND ts>now()-interval '24 hours'`, ccy).Scan(&qty); err != nil {
		log.Printf("WARN [ledger] 费腿归因界读败 %s——按零界（不可归因照升）: %v", ccy, err)
		return 0
	}
	if isBaseCCY(ccy) {
		return qty
	}
	px, ok := r.diffPx(ctx, "okx", ccy)
	if !ok {
		return 0
	}
	return qty * px
}
