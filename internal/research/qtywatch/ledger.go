package qtywatch

import (
	"context"
	"fmt"
	"strings"

	"o/internal/platform/legset"
)

// ledgerQty 账本侧 {ccy:qty} 向量（venue 折叠面——账户归户在对拍
// 本体做，本臂只比总量）：fin_cashflow venue='okx' 非 earn_in/out
// 全量（recon_acct.go:103 同谓词 venue 折叠）+ parked(earn 域)+
// dcdBase(dcd 域)+nativeBase(trading 域) 三组件 venue 级原键
// （组件=调用方 ledger.ReconSets 单源出——谓词漂移=对拍面同源
// 消费禁第二副本）。mtm 浮盈 USD 口径不入币量域=结构性不加（recon
// 加 mtm 是 USD 对拍两侧同基需要——币量对照 venue 侧 cashBal+
// stgyEq 本不含 upl，两侧天然同基零需镜像）。
// 返回 (向量, qty豁免表, usd静态豁免表)。
func (r *Runner) ledgerQty(ctx context.Context,
	parked, dcdBase, nativeBase map[[2]string]float64) (map[string]float64,
	map[string]float64, map[string]float64, error) {

	out := map[string]float64{}
	rows, err := r.fin.Query(ctx, `SELECT ccy, COALESCE(sum(amount),0)
		FROM fin_cashflow
		WHERE venue='okx' AND kind NOT IN ('earn_in','earn_out')
		GROUP BY ccy`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("fin_cashflow 聚合: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ccy string
		var amt float64
		if err := rows.Scan(&ccy, &amt); err != nil {
			return nil, nil, nil, fmt.Errorf("fin_cashflow 扫败: %w", err)
		}
		out[strings.ToUpper(ccy)] += amt
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("fin_cashflow 行读败: %w", err)
	}
	for _, comp := range []map[[2]string]float64{parked, dcdBase, nativeBase} {
		for k, v := range comp {
			if k[0] == "okx" {
				out[strings.ToUpper(k[1])] += v
			}
		}
	}

	// qty 豁免（O-38064 S2 同源谓词 venue 折叠——recon 按 account_id
	// 精确扣，本臂跨账户合计=宁宽勿漏方向多豁非漏报；畸形 units 行
	// 不计 fail-closed 向多报）。
	qex := map[string]float64{}
	qrows, err := r.fin.Query(ctx, `SELECT ccy, COALESCE(sum(u),0) FROM (
		SELECT ccy, (split_part(resolver,':',2))::numeric u
		FROM fin_known_residual
		WHERE venue='okx' AND state='active' AND expires_at>now()
		  AND resolver LIKE 'qty:%'
		  AND split_part(resolver,':',2) ~ '^-?[0-9]+(\.[0-9]+)?$') t
		GROUP BY ccy`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("qty 豁免读败: %w", err)
	}
	defer qrows.Close()
	for qrows.Next() {
		var ccy string
		var u float64
		if err := qrows.Scan(&ccy, &u); err != nil {
			return nil, nil, nil, fmt.Errorf("qty 豁免扫败: %w", err)
		}
		qex[strings.ToUpper(ccy)] = u
	}
	if err := qrows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("qty 豁免行读败: %w", err)
	}

	// USD 静态豁免近似（trackedExempt resolver 机件不复制——破带/
	// 回退语义归 ledger recon 本体；静态行合计=已定性豁免下界，
	// 跟踪行漏计=容差偏小=多报向 fail-safe）。qty:% resolver 行
	// amount_usd 不入（residual_tracked.go:80-91 双计病灶同律）。
	uex := map[string]float64{}
	urows, err := r.fin.Query(ctx, `SELECT ccy, COALESCE(sum(amount_usd),0)
		FROM fin_known_residual
		WHERE venue='okx' AND state='active' AND expires_at>now()
		  AND coalesce(resolver,'')='' AND coalesce(account_id,'')<>''
		GROUP BY ccy`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("usd 豁免读败: %w", err)
	}
	defer urows.Close()
	for urows.Next() {
		var ccy string
		var u float64
		if err := urows.Scan(&ccy, &u); err != nil {
			return nil, nil, nil, fmt.Errorf("usd 豁免扫败: %w", err)
		}
		uex[strings.ToUpper(ccy)] = u
	}
	if err := urows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("usd 豁免行读败: %w", err)
	}
	return out, qex, uex, nil
}

// prices 币→USDT 鲜价表（diff_px.go S1 两级源同构批量面：
// md_tick_scan 本键 venue 先→md_ticks∪md_mark_index 补；鲜度界
// 10min 同 diffPxMaxAge——陈行=无价按 fail-closed 照报不估）。
// 返回 map[ccy]px（大写键）；缺席=无价。
func (r *Runner) prices(ctx context.Context) (map[string]float64, error) {
	out := map[string]float64{}
	fresh := "10 minutes"
	// 级① md_tick_scan venue='okx'——inst_id 尾缀 -USDT/-USDT-SWAP
	// 折 ccy 基座（现货对优先——同 inst 双形时现货行先入不被覆写）。
	rows, err := r.pool.Query(ctx, `SELECT inst_id, last FROM md_tick_scan
		WHERE venue='okx' AND last>0 AND ts > now()-$1::interval`, fresh)
	if err != nil {
		return nil, fmt.Errorf("md_tick_scan 读败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var inst string
		var px float64
		if err := rows.Scan(&inst, &px); err != nil {
			return nil, fmt.Errorf("md_tick_scan 扫败: %w", err)
		}
		ccy, ok := ccyOfInst(inst)
		if !ok {
			continue
		}
		if _, dup := out[ccy]; !dup || !legset.IsSwapInst(inst) {
			out[ccy] = px // 现货对优先——SWAP 行不覆写现货价
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("md_tick_scan 行读败: %w", err)
	}
	// 级② md_ticks（venue<>'sim'）∪ md_mark_index 补缺——各源内取
	// 最新行（DISTINCT ON ts DESC）；批量面一次拉全两表，内存量=
	// 活跃 inst 数百级可忽略，调用方按需取价。
	trows, err := r.pool.Query(ctx, `SELECT DISTINCT ON (inst_id) inst_id, last
		FROM md_ticks WHERE venue<>'sim' AND ts > now()-$1::interval
		ORDER BY inst_id, ts DESC`, fresh)
	if err != nil {
		return nil, fmt.Errorf("md_ticks 读败: %w", err)
	}
	defer trows.Close()
	for trows.Next() {
		var inst string
		var px float64
		if err := trows.Scan(&inst, &px); err != nil {
			return nil, fmt.Errorf("md_ticks 扫败: %w", err)
		}
		ccy, ok := ccyOfInst(inst)
		if ok {
			if _, have := out[ccy]; !have {
				out[ccy] = px
			}
		}
	}
	if err := trows.Err(); err != nil {
		return nil, fmt.Errorf("md_ticks 行读败: %w", err)
	}
	mrows, err := r.pool.Query(ctx, `SELECT DISTINCT ON (inst_id) inst_id, px
		FROM md_mark_index WHERE ts > now()-$1::interval
		ORDER BY inst_id, ts DESC`, fresh)
	if err != nil {
		return nil, fmt.Errorf("md_mark_index 读败: %w", err)
	}
	defer mrows.Close()
	for mrows.Next() {
		var inst string
		var px float64
		if err := mrows.Scan(&inst, &px); err != nil {
			return nil, fmt.Errorf("md_mark_index 扫败: %w", err)
		}
		ccy, ok := ccyOfInst(inst)
		if ok {
			if _, have := out[ccy]; !have {
				out[ccy] = px
			}
		}
	}
	if err := mrows.Err(); err != nil {
		return nil, fmt.Errorf("md_mark_index 行读败: %w", err)
	}
	return out, nil
}

// ccyOfInst inst_id→币基座（X-USDT 现货对与 X-USDT-SWAP 衍生品对
// 同折 X——报价腿 USDT 系才产价；USDC 报价对不入本价图由调用方
// 价缺按无价判）。SWAP 尾判=legset.IsUSDTSwapInst 单源（硬编码
// 闸同谓词收编面）。
func ccyOfInst(inst string) (string, bool) {
	if legset.IsUSDTSwapInst(inst) {
		base := strings.TrimSuffix(inst, "-USDT-SWAP")
		if base != "" && !strings.Contains(base, "-") {
			return strings.ToUpper(base), true
		}
		return "", false
	}
	if strings.HasSuffix(inst, "-USDT") {
		base := strings.TrimSuffix(inst, "-USDT")
		if base != "" && !strings.Contains(base, "-") {
			return strings.ToUpper(base), true
		}
	}
	return "", false
}
