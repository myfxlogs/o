package ledger

// manual_recon_evidence.go —— O-70340 归因证据采集面（manual_recon.go
// 拆出——棘轮闸）：venue 流水/仓位/未投影账单三源读径+O 排除双闸
// SQL 实现+MT5 deal 腿互证。

import (
	"context"
	"fmt"
	"time"
)

// mrFlow 外部流证据行（fin_cashflow 投影——bill_id/ord_id 经
// fin_venue_bill.raw 溯源，venue 流水一等证据随行）。
type mrFlow struct {
	ID         int64     `json:"id"`
	AccountID  string    `json:"account_id"`
	Kind       string    `json:"kind"`
	Amount     float64   `json:"amount"`
	OccurredAt time.Time `json:"occurred_at"`
	BillID     string    `json:"bill_id,omitempty"`
	OrdID      string    `json:"ord_id,omitempty"`
	SrcTable   string    `json:"-"`
	Manual     bool      `json:"-"`
}

// mrPos 仓位证据行（fin_external_position 册外仓 ∨ fin_venue_position
// MT5 手动仓——opened/closed/enrolled 窗内位移）。
type mrPos struct {
	Src       string     `json:"src"`
	ID        int64      `json:"id"`
	AccountID string     `json:"account_id"`
	InstID    string     `json:"inst_id"`
	State     string     `json:"state"`
	OpenedAt  *time.Time `json:"opened_at,omitempty"`
	ClosedAt  *time.Time `json:"closed_at,omitempty"`
	UplUSD    *float64   `json:"upl_usd,omitempty"`
	Realized  *float64   `json:"realized,omitempty"`
}

// manualFlows 未属 O 执行的外部流集——fin_cashflow 投影窗内全量，
// O 排除双闸在 SQL 层（position_ref 非空=已归仓 O 仓；OKX bill
// clOrdId 命中 leg/risk_decision=O 自执行）。系统内部族
// （earn/acct_transfer/interest/dcd）与 O 腿源不入候选。
func (r *Runner) manualFlows(ctx context.Context, venue, ccy string,
	start, end time.Time) ([]mrFlow, error) {
	rows, err := r.pool.Query(ctx, `SELECT cf.id, COALESCE(cf.account_id,''), cf.kind,
		cf.amount, cf.occurred_at, cf.source_table,
		COALESCE(vb.bill_id,''), COALESCE(vb.raw->>'ordId','')
		FROM fin_cashflow cf
		LEFT JOIN fin_venue_bill vb
		  ON cf.source_table='fin_venue_bill' AND vb.id=cf.source_ref
		WHERE cf.venue=$1 AND cf.ccy=$2
		  AND cf.occurred_at BETWEEN $3 AND $4
		  AND cf.kind NOT IN ('earn_in','earn_out','acct_transfer','interest','dcd_in','dcd_out')
		  AND cf.source_table IS DISTINCT FROM 'fin_order_leg'
		  AND cf.position_ref IS NULL
		  AND NOT (NULLIF(vb.raw->>'clOrdId','') IS NOT NULL AND (
			EXISTS(SELECT 1 FROM fin_order_leg l
				WHERE l.venue=$1 AND l.cl_ord_id=vb.raw->>'clOrdId')
		 OR EXISTS(SELECT 1 FROM fin_risk_decision d
				WHERE d.intent->>'cl_ord_id'=vb.raw->>'clOrdId')))
		ORDER BY cf.occurred_at, cf.id`, venue, ccy, start, end)
	if err != nil {
		return nil, fmt.Errorf("外部流读败: %w", err)
	}
	defer rows.Close()
	var out []mrFlow
	for rows.Next() {
		var f mrFlow
		var amt float64
		if err := rows.Scan(&f.ID, &f.AccountID, &f.Kind, &amt, &f.OccurredAt,
			&f.SrcTable, &f.BillID, &f.OrdID); err != nil {
			return nil, fmt.Errorf("外部流扫败: %w", err)
		}
		f.Amount = amt
		out = append(out, f)
	}
	return out, rows.Err()
}

// manualPositions 仓位证据——fin_external_position（OKX 册外仓）∪
// fin_venue_position（MT5 手动仓，本表构造即非 O）opened/closed/
// enrolled 窗内位移行。
func (r *Runner) manualPositions(ctx context.Context, venue string,
	start, end time.Time) ([]mrPos, error) {
	var out []mrPos
	rows, err := r.pool.Query(ctx, `SELECT id, COALESCE(account_id,''), inst_id,
		state, opened_at, closed_at, upl_usd
		FROM fin_external_position
		WHERE venue=$1 AND (opened_at BETWEEN $2 AND $3 OR closed_at BETWEEN $2 AND $3
			OR enrolled_at BETWEEN $2 AND $3)
		ORDER BY id`, venue, start, end)
	if err != nil {
		return nil, fmt.Errorf("册外仓证据读败: %w", err)
	}
	for rows.Next() {
		var p mrPos
		var opened, closed *time.Time
		var upl *float64
		if err := rows.Scan(&p.ID, &p.AccountID, &p.InstID, &p.State,
			&opened, &closed, &upl); err != nil {
			rows.Close()
			return nil, err
		}
		p.Src, p.OpenedAt, p.ClosedAt, p.UplUSD = "fin_external_position", opened, closed, upl
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows2, err := r.pool.Query(ctx, `SELECT id, COALESCE(account_id,''), symbol,
		state, open_ts, close_ts, realized
		FROM fin_venue_position
		WHERE venue=$1 AND (open_ts BETWEEN $2 AND $3 OR close_ts BETWEEN $2 AND $3)
		ORDER BY id`, venue, start, end)
	if err != nil {
		return nil, fmt.Errorf("手动仓证据读败: %w", err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var p mrPos
		var opened, closed *time.Time
		var realized *float64
		if err := rows2.Scan(&p.ID, &p.AccountID, &p.InstID, &p.State,
			&opened, &closed, &realized); err != nil {
			return nil, err
		}
		p.Src, p.OpenedAt, p.ClosedAt, p.Realized = "fin_venue_position", opened, closed, realized
		out = append(out, p)
	}
	return out, rows2.Err()
}

// manualUnbookedBills OKX venue 流水未投影集——trade 族 bill（pnl/fee
// 非零）窗内存在而无 fin_cashflow 投影=ingest 缺口嫌疑（自动补账
// 禁——ingest 写径归 funding 域，本环只显形不代写）。
func (r *Runner) manualUnbookedBills(ctx context.Context, venue, ccy string,
	start, end time.Time) ([]mrFlow, error) {
	rows, err := r.pool.Query(ctx, `SELECT vb.id, vb.bill_id, vb.bal_chg, vb.ts,
		COALESCE(vb.raw->>'ordId','')
		FROM fin_venue_bill vb
		WHERE vb.ccy=$2 AND vb.ts BETWEEN $3 AND $4
		  AND (vb.pnl<>0 OR vb.fee<>0)
		  AND NOT EXISTS(SELECT 1 FROM fin_cashflow cf
			WHERE cf.source_table='fin_venue_bill' AND cf.source_ref=vb.id)
		  AND NOT (NULLIF(vb.raw->>'clOrdId','') IS NOT NULL AND (
			EXISTS(SELECT 1 FROM fin_order_leg l
				WHERE l.venue=$1 AND l.cl_ord_id=vb.raw->>'clOrdId')
		 OR EXISTS(SELECT 1 FROM fin_risk_decision d
				WHERE d.intent->>'cl_ord_id'=vb.raw->>'clOrdId')))
		ORDER BY vb.ts, vb.id`, venue, ccy, start, end)
	if err != nil {
		return nil, fmt.Errorf("未投影账单读败: %w", err)
	}
	defer rows.Close()
	var out []mrFlow
	for rows.Next() {
		var f mrFlow
		if err := rows.Scan(&f.ID, &f.BillID, &f.Amount, &f.OccurredAt, &f.OrdID); err != nil {
			return nil, err
		}
		f.Kind, f.SrcTable = "unbooked_bill", "fin_venue_bill"
		out = append(out, f)
	}
	return out, rows.Err()
}

// manualDealCorroborate MT5 deal 腿互证集——fin_venue_position 手动仓
// 同账户 close_ts 与 deal occurred_at ±15min 时窗命中=manual 真凭
// （O 单 position_ref 归仓成功已由 SQL 闸排；归仓失败的 O deal 无此
// 仓实证=不入和——fail-safe）。返回命中 fin_cashflow.id 集。
func (r *Runner) manualDealCorroborate(ctx context.Context,
	flows []mrFlow, positions []mrPos) (map[int64]bool, error) {
	out := map[int64]bool{}
	var deals []mrFlow
	for _, f := range flows {
		if f.SrcTable == "mt5_deal" && manualTradeKind(f.Kind) {
			deals = append(deals, f)
		}
	}
	if len(deals) == 0 {
		return out, nil
	}
	for _, f := range deals {
		for _, p := range positions {
			if p.Src != "fin_venue_position" || p.AccountID != f.AccountID ||
				p.ClosedAt == nil {
				continue
			}
			if p.Realized != nil && mrNear(*p.Realized, f.Amount, 0.01) &&
				absDur(p.ClosedAt.Sub(f.OccurredAt)) <= 15*time.Minute {
				out[f.ID] = true
				break
			}
		}
	}
	return out, nil
}

// flowIsManual 外部流判定——fin_venue_bill 投影=venue 流水一等证据
// （O 已双闸排）；mt5_deal 须互证命中；余源表=不可证=other 桶。
func flowIsManual(f mrFlow, corroborated map[int64]bool) bool {
	switch f.SrcTable {
	case "fin_venue_bill":
		return true
	case "mt5_deal":
		if manualTradeKind(f.Kind) {
			return corroborated[f.ID]
		}
		return true // Balance 族 deal=外部资金操作本质
	}
	return false
}

func manualTradeKind(k string) bool {
	switch k {
	case "trade_pnl", "fee", "funding_settle", "spot_buy", "spot_sell":
		return true
	}
	return false
}
