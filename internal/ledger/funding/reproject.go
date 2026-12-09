// reproject.go —— O-70820 账实核销环·重投影件：fin_venue_bill 源行已落
// 而 cashflow 未投影=黑洞伤（源行幂等键先占+投影写败=永久漏记，审计
// #85597 同根）——对账径扫「无 cashflow 子行」源行按窗重投影，
// 分派走 projectBill 同一函数（口径零漂移）。窗界=调用方钉（常态环
// 72h——黑洞是当下崩溃病非史案；更早未投影=遗产分类只报不修，
// 其正确处置须逐案判旧径口径非本件射程）。计价币腿 spotQuote 自带
// clOrdId 覆盖判别（已记=零写），原生币腿加同额他源覆盖闸防双计。
package funding

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ReprojectStats 重投影扫结果（日报行原料——scanned=窗内无子行源行数，
// healed=本次补写腿数对应源行数，empty=分派判零写（合法空：划转排除/
// 覆盖/闭集外），failed=单行写败跳过数）。
type ReprojectStats struct {
	Scanned int            `json:"scanned"`
	Healed  int            `json:"healed"`
	Empty   int            `json:"empty"`
	Failed  int            `json:"failed"`
	ByCcy   map[string]int `json:"by_ccy"`
}

// billRow fin_venue_bill 源行→Bill 重建（raw 内 clOrdId/ordId 判别键
// 解析回填——O-39310 判别面同源）。
type billRow struct {
	ID       int64
	BillID   string
	Ts       time.Time
	InstID   string
	InstType string
	Ccy      string
	Type     string
	SubType  string
	BalChg   float64
	Fee      float64
	Pnl      float64
	Sz       float64
	Px       float64
	Raw      json.RawMessage
}

func (r billRow) toBill() Bill {
	b := Bill{BillID: r.BillID, Type: r.Type, SubType: r.SubType,
		InstID: r.InstID, InstType: r.InstType, Ccy: r.Ccy,
		TsMs: r.Ts.UnixMilli(), BalChg: r.BalChg, Fee: r.Fee, Pnl: r.Pnl,
		Sz: r.Sz, Px: r.Px, Raw: r.Raw}
	var keys struct {
		OrdID   string `json:"ordId"`
		ClOrdID string `json:"clOrdId"`
	}
	_ = json.Unmarshal(r.Raw, &keys)
	b.OrdID, b.ClOrdID = keys.OrdID, keys.ClOrdID
	return b
}

// coveredElsewhere 原生币腿他源覆盖闸——同 ccy 同量级（|amount−gross|
// ≤max(1e-8,|gross|×1e-6)）±10s 窗内存在非 fin_venue_bill 源 cashflow
// 行=该腿已由别径入账（旧径 legCash/manual/recon），重投影=双计禁。
// 仅原生币腿需要——计价币腿 spotQuote 内建 clOrdId 判别已覆盖。
func (i *Ingester) coveredElsewhere(ctx context.Context, b Bill, gross float64) (bool, error) {
	ccy := b.Ccy
	if ccy == "" {
		ccy = "USDT"
	}
	if ccy == "USDT" || ccy == "USD" {
		return false, nil
	}
	var hit bool
	err := i.pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM fin_cashflow
		WHERE ccy=$1 AND source_table<>'fin_venue_bill'
		  AND kind IN ('spot_buy','spot_sell','unmapped_bill','manual_close','manual_open','recon_adjust')
		  AND abs(amount-$2) <= greatest(1e-8, abs($2)*1e-6)
		  AND occurred_at BETWEEN $3::timestamptz - interval '10 seconds'
		                     AND $3::timestamptz + interval '10 seconds')`,
		ccy, gross, time.UnixMilli(b.TsMs).UTC()).Scan(&hit)
	return hit, err
}

// ReprojectMissing 窗内未投影源行重投影（acct bills 域——ab- 前缀
// asset bills 走姊妹 ingester 分派律不在本径）。返回逐行结果供
// 日报分解；单行败=计数跳过不炸整扫（下拍续愈——黑洞伤幂等可重入：
// 补写成功后该行有子行=下扫自动出集）。
func (i *Ingester) ReprojectMissing(ctx context.Context,
	since time.Time) (ReprojectStats, error) {
	st := ReprojectStats{ByCcy: map[string]int{}}
	rows, err := i.pool.Query(ctx, `SELECT id,bill_id,ts,inst_id,inst_type,ccy,type,sub_type,
		bal_chg,fee,pnl,sz,px,raw FROM fin_venue_bill
		WHERE ts >= $1 AND bill_id NOT LIKE 'ab-%'
		  AND NOT EXISTS(SELECT 1 FROM fin_cashflow c
		    WHERE c.source_table='fin_venue_bill' AND c.source_ref=fin_venue_bill.id)
		ORDER BY ts`, since)
	if err != nil {
		return st, fmt.Errorf("未投影源行扫: %w", err)
	}
	var bills []billRow
	for rows.Next() {
		var r billRow
		if err := rows.Scan(&r.ID, &r.BillID, &r.Ts, &r.InstID, &r.InstType,
			&r.Ccy, &r.Type, &r.SubType, &r.BalChg, &r.Fee, &r.Pnl,
			&r.Sz, &r.Px, &r.Raw); err != nil {
			rows.Close()
			return st, fmt.Errorf("未投影源行读: %w", err)
		}
		bills = append(bills, r)
	}
	rows.Close()
	for _, r := range bills {
		st.Scanned++
		b := r.toBill()
		ccy := b.Ccy
		if ccy == "" {
			ccy = "USDT"
		}
		// 原生币腿他源覆盖闸（gross=balChg−fee 同 spotNative 口径）。
		gross := b.BalChg - b.Fee
		if covered, cerr := i.coveredElsewhere(ctx, b, gross); cerr != nil {
			st.Failed++
			continue
		} else if covered {
			st.Empty++
			st.ByCcy[ccy+":covered"]++
			continue
		}
		n, perr := i.projectBillTx(ctx, b, r.ID, r.Ts, true)
		if perr != nil {
			st.Failed++
			continue
		}
		if n > 0 {
			st.Healed++
			st.ByCcy[ccy]++
		} else {
			st.Empty++
			st.ByCcy[ccy+":empty"]++
		}
	}
	return st, nil
}
