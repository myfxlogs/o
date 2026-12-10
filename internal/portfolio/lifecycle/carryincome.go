// carryincome.go —— O-99730 收租族实收腿/仓净额读面+USD 折算件：
// carryLegs 归仓链腿行读 / carryUSDRate 币种折算率 / carryPosIncomes
// 平仓仓净额样本 / carryIncomeCaliber 口径判词串——carrytrack.go
// carryLiveGate 的取证供给层拆出（棘轮闸 300 线内）。
package lifecycle

import (
	"context"
	"fmt"
	"strings"

	"o/internal/platform/execfam"
)

// carryLeg 收租实收/费用腿行（ccy+amount——逐行返供币种折算，聚合
// 前不预折：原生币腿须先查价源）。
type carryLeg struct {
	ccy string
	amt float64
}

// carryLegs 归仓链腿行读（fin_cashflow.position_ref→fin_position.
// strategy_ref——禁另造归因同 carryLiveGate 原注；kinds=族册分量集）。
func (r *Runner) carryLegs(ctx context.Context, strategyID int64, kinds []string) ([]carryLeg, error) {
	rows, err := r.pool.Query(ctx, `SELECT cf.ccy, cf.amount FROM fin_cashflow cf
		JOIN fin_position p ON p.id=cf.position_ref
		WHERE p.strategy_ref=$1 AND cf.kind = ANY($2)`, strategyID, kinds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []carryLeg
	for rows.Next() {
		var l carryLeg
		if err := rows.Scan(&l.ccy, &l.amt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// carryUSDRate 币种→USD 折算率：USDT/USD=1 本位直通；原生币=md_ticks
// <ccy>-USDT 最新 last 现价（venue<>'sim' 本地 WS 行——dcd_paper 价源
// 径同源；rates 缓存 map 由调用侧持，同 ccy 多腿只查一次）。
// 价缺/非正=ok=false——调用侧 fail-closed 不虚构等值（O-34287 原生币
// 各记各域律的反面：跨域求和必须先折算，折不出=证据不足非放行）。
func (r *Runner) carryUSDRate(ctx context.Context, ccy string, rates map[string]float64) (float64, bool) {
	if ccy == "USDT" || ccy == "USD" {
		return 1, true
	}
	if v, ok := rates[ccy]; ok {
		return v, true
	}
	var px float64
	if err := r.pool.QueryRow(ctx, `SELECT last FROM md_ticks
		WHERE inst_id=$1 AND venue<>'sim' ORDER BY ts DESC LIMIT 1`,
		ccy+"-USDT").Scan(&px); err != nil || px <= 0 {
		return 0, false
	}
	rates[ccy] = px
	return px, true
}

// carryLegUSD 单腿 USD 折算（amt×rate——rate>0 符号保真，正占比判
// 读原币符号等价）。折算口径=当下现价近似——历史腿非结算时点价，
// 判据=符号/量级/费率界足用，精确市值归对账面不虚构。
func (r *Runner) carryLegUSD(ctx context.Context, l carryLeg, rates map[string]float64) (float64, bool) {
	rate, ok := r.carryUSDRate(ctx, l.ccy, rates)
	if !ok {
		return 0, false
	}
	return l.amt * rate, true
}

// carryPosIncomes 平仓仓净额样本（收敛终值族 Pos 口径——state='closed'
// 仓逐仓 Σ(Pos kinds) USD 折算：spot_buy/sell 本金腿对敲后净额=现货
// 侧实现盈亏，trade_pnl=衍生品腿实现盈亏，仓级合=收敛租金全谱；
// 逐腿计数会把 spot_buy 本金负额当独立负样本污染正占比，故仓级
// 聚合每仓=1 样本。持仓中仓不产样本——本金未对敲=未实现不冒充
// 实收（收敛租金不虚构加速，季度仓慢如实）。
func (r *Runner) carryPosIncomes(ctx context.Context, strategyID int64, kinds []string, rates map[string]float64) ([]float64, error) {
	rows, err := r.pool.Query(ctx, `SELECT p.id, cf.ccy, cf.amount FROM fin_position p
		JOIN fin_cashflow cf ON cf.position_ref=p.id
		WHERE p.strategy_ref=$1 AND p.state='closed' AND cf.kind = ANY($2)
		ORDER BY p.id`, strategyID, kinds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []float64
	var curID int64
	var curSum float64
	flush := func() {
		if curID != 0 {
			out = append(out, curSum)
			curSum = 0
		}
	}
	for rows.Next() {
		var pid int64
		var l carryLeg
		if err := rows.Scan(&pid, &l.ccy, &l.amt); err != nil {
			return nil, err
		}
		if pid != curID {
			flush()
			curID = pid
		}
		usd, ok := r.carryLegUSD(ctx, l, rates)
		if !ok {
			return nil, fmt.Errorf("实收币种折算价缺（ccy=%s——md_ticks %s-USDT 无有效现价）", l.ccy, l.ccy)
		}
		curSum += usd
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	flush()
	return out, nil
}

// carryIncomeCaliber 实收口径判词串（reason 件——腿级/仓级净额分
// 轨命名，审计面可辨样本形）。
func carryIncomeCaliber(spec execfam.CarryIncomeSpec) string {
	var parts []string
	if len(spec.Legs) > 0 {
		parts = append(parts, "腿级["+strings.Join(spec.Legs, "/")+"]")
	}
	if len(spec.Pos) > 0 {
		parts = append(parts, "仓净额["+strings.Join(spec.Pos, "/")+"]")
	}
	return strings.Join(parts, "+")
}
