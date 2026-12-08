package qtywatch

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// venueQty venue 实读 {ccy:qty} 全币种快照——与 cmd/core okxQtyNAV
// 三分量+fin_transit_hold 在途回加同构（钱径判据件只述不闸——本臂
// 观测面独立重建，禁 import cmd/core）。wlSet=ledger.ReconSets
// 账户域键集（dcd settleCcy 已注册 funding/earn 域者由分量②捕获
// 防双计判据）。读败任一分量=整拍让位（部分向量=假差成批——
// fail-closed 同钱径判例）。
func (r *Runner) venueQty(ctx context.Context, wlSet map[[2]string]bool) (map[string]float64, error) {
	out := map[string]float64{}
	add := func(ccy string, v float64) {
		ccy = strings.ToUpper(strings.TrimSpace(ccy))
		if ccy == "" || v == 0 {
			return
		}
		out[ccy] += v
	}

	// 分量① 交易户现金基：cashBal+stgyEq（upl 不入量域——mtm 偏移
	// 归 USD 口径件，同 okxQtyNAV 判据）。
	raw, err := r.get.Get(ctx, "/api/v5/account/balance")
	if err != nil {
		return nil, fmt.Errorf("account/balance: %w", err)
	}
	var balRows []struct {
		Details []struct {
			Ccy     string `json:"ccy"`
			CashBal string `json:"cashBal"`
			StgyEq  string `json:"stgyEq"`
		} `json:"details"`
	}
	if err := json.Unmarshal(raw, &balRows); err != nil {
		return nil, fmt.Errorf("account/balance parse: %w", err)
	}
	for _, row := range balRows {
		for _, d := range row.Details {
			add(d.Ccy, parseF(d.CashBal)+parseF(d.StgyEq))
		}
	}

	// 分量② funding 户 bal（earn/dcd 回款终点面）。
	raw, err = r.get.Get(ctx, "/api/v5/asset/balances")
	if err != nil {
		return nil, fmt.Errorf("asset/balances: %w", err)
	}
	var fundRows []struct {
		Ccy string `json:"ccy"`
		Bal string `json:"bal"`
	}
	if err := json.Unmarshal(raw, &fundRows); err != nil {
		return nil, fmt.Errorf("asset/balances parse: %w", err)
	}
	for _, d := range fundRows {
		add(d.Ccy, parseF(d.Bal))
	}

	// 分量③ savings 余额（amt——EarnSimple 在持面）。
	raw, err = r.get.Get(ctx, "/api/v5/finance/savings/balance")
	if err != nil {
		return nil, fmt.Errorf("savings/balance: %w", err)
	}
	var savRows []struct {
		Ccy string `json:"ccy"`
		Amt string `json:"amt"`
	}
	if err := json.Unmarshal(raw, &savRows); err != nil {
		return nil, fmt.Errorf("savings/balance parse: %w", err)
	}
	for _, d := range savRows {
		add(d.Ccy, parseF(d.Amt))
	}

	// 分量④ dcd 在持/在途名义（live/pending_*→notional；settled/
	// redeemed→settle 腿——settleCcy 已注册 funding 户者已由分量②
	// 捕获防双计，同 okxQtyNAV dcd 判例）。
	raw, err = r.get.Get(ctx, "/api/v5/finance/sfp/dcd/order-history?limit=100")
	if err != nil {
		return nil, fmt.Errorf("dcd/order-history: %w", err)
	}
	var dcdRows []struct {
		State       string `json:"state"`
		NotionalCcy string `json:"notionalCcy"`
		NotionalSz  string `json:"notionalSz"`
		SettleCcy   string `json:"settleCcy"`
		SettleSz    string `json:"settleSz"`
	}
	if err := json.Unmarshal(raw, &dcdRows); err != nil {
		return nil, fmt.Errorf("dcd/order-history parse: %w", err)
	}
	for _, od := range dcdRows {
		switch strings.ToLower(od.State) {
		case "live", "pending_settle", "pending_redeem":
			add(od.NotionalCcy, parseF(od.NotionalSz))
		case "settled", "redeemed":
			sc := strings.ToUpper(strings.TrimSpace(od.SettleCcy))
			if sc == "" {
				continue
			}
			if wlSet[[2]string{"okx:funding", sc}] || wlSet[[2]string{"okx:earn", sc}] {
				continue // settleCcy 已注册资金/Earn 户——分量② funding bal 已捕获防双计
			}
			add(sc, parseF(od.SettleSz))
		}
	}

	// 分量⑤ fin_transit_hold 在途回加（未结算挂账=钱仍归我们——
	// 账面侧现金流未落时 venue 侧先认；无 venue 列=全 venue 在途
	// 合计，okx 拆账粒度本表不载——venue_qty.go:80 同谓词沿用）。
	if r.fin != nil {
		rows, err := r.fin.Query(ctx, `SELECT ccy, COALESCE(sum(amt),0) FROM fin_transit_hold
			WHERE until>now() GROUP BY ccy`)
		if err != nil {
			return nil, fmt.Errorf("fin_transit_hold: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var ccy string
			var amt float64
			if err := rows.Scan(&ccy, &amt); err != nil {
				return nil, fmt.Errorf("fin_transit_hold scan: %w", err)
			}
			add(ccy, amt)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("fin_transit_hold rows: %w", err)
		}
	}
	return out, nil
}

func parseF(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}
