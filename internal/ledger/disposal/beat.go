package disposal

// beat.go —— O-100015 机制面(b)：type27/28 处置当日简报 beat。
// 日扫 fin_venue_bill convert 对（type∈{'27','28'}——OKX
// easy-convert/asset-convert 双腿行：非USDT腿负 bal_chg+USDT腿
// 正 bal_chg 同 ts 成对），逐笔归册（assetbook.Resolve）聚合：
// 币种/额/所得USDT/依据册。≥$1 列示（$1-50档章法简报义务面），
// <$1 只计数（月结可见即可——日频计数已超配）。无处置日零行。
// 写径=escpost.Observe 唯一径（探测席观测档——业主视野面）。

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/assetbook"
	"o/internal/platform/escpost"
)

// DisposalRow 单笔处置聚合行（beat 内部形）。
type DisposalRow struct {
	CCY  string
	Amt  float64
	USDP float64 // 所得 USDT（对腿 bal_chg 实收）
	Book assetbook.Book
	Src  string // manual|derived|default
}

// ScanDay 扫单日 convert 处置——返回 ≥$1 行集+<$1 计数+总额。
// day=UTC 日期；对腿配对按同 ts 相邻 USDT 正腿（venue bill 同
// convert 两腿 ts 相同——实证 O-100010 核销批）。
func ScanDay(ctx context.Context, pool *pgxpool.Pool, day time.Time) ([]DisposalRow, int, float64, error) {
	rows, err := pool.Query(ctx, `SELECT ccy, bal_chg, sz, px, ts
		FROM fin_venue_bill
		WHERE type IN ('27','28') AND ts::date=$1
		ORDER BY ts, id`, day.Format("2006-01-02"))
	if err != nil {
		return nil, 0, 0, err
	}
	type leg struct {
		ccy, ts string
		chg     float64
		sz, px  float64
	}
	var legs []leg
	for rows.Next() {
		var l leg
		var ts time.Time
		if err := rows.Scan(&l.ccy, &l.chg, &l.sz, &l.px, &ts); err != nil {
			rows.Close()
			return nil, 0, 0, err
		}
		l.ts = ts.UTC().Format("2006-01-02 15:04:05.000000")
		legs = append(legs, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, 0, err
	}
	// 配对：非USDT负腿找同 ts USDT 正腿=所得；找不到按 sz×px 估
	// （px=USDT价——type27/28 实证 px 语义=计价 USDT/单位）。
	usdtAt := map[string]float64{}
	for _, l := range legs {
		if l.ccy == "USDT" && l.chg > 0 {
			usdtAt[l.ts] += l.chg
		}
	}
	idx, err := assetbook.Load(ctx, pool)
	if err != nil {
		return nil, 0, 0, err
	}
	var out []DisposalRow
	dustN := 0
	var total float64
	for _, l := range legs {
		if l.ccy == "USDT" || l.chg >= 0 {
			continue // USDT腿/正chrg非USDT腿不算处置源（转入向）
		}
		usd := usdtAt[l.ts]
		if usd <= 0 && l.px > 0 {
			usd = l.sz * l.px
		}
		if usd <= 0 {
			continue // 无法估值不入简报（诚实边界）
		}
		book, e := idx.Resolve("okx", "", l.ccy)
		src := "default"
		if e.Src != "" {
			src = e.Src
		}
		if usd < 1 {
			dustN++
			continue
		}
		out = append(out, DisposalRow{CCY: l.ccy, Amt: l.sz, USDP: usd, Book: book, Src: src})
		total += usd
	}
	return out, dustN, total, nil
}

// Beat 当日简报——day=目标 UTC 日；scope=disposal_brief:YYYY-MM-DD
// 当日幂等（同 scope 已有观测行=跳过——beat 重跑不双写）。
// 返回是否落行。
func Beat(ctx context.Context, pool *pgxpool.Pool, day time.Time) (bool, error) {
	scope := "disposal_brief:" + day.Format("2006-01-02")
	var dup int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='观测' AND esc_class='asset_disposal' AND esc_scope=$1`,
		scope).Scan(&dup); err != nil {
		return false, err
	}
	if dup > 0 {
		return false, nil
	}
	rows, dustN, total, err := ScanDay(ctx, pool, day)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil // 无处置日零行（不噪声）
	}
	var b strings.Builder
	fmt.Fprintf(&b, "处置简报 %s：%d笔≥$1 合计$%.2f", day.Format("01-02"), len(rows), total)
	for _, r := range rows {
		fmt.Fprintf(&b, "；%s %.6g→$%.2f[%s/%s]", r.CCY, r.Amt, r.USDP, r.Book, r.Src)
	}
	if dustN > 0 {
		fmt.Fprintf(&b, "；<$1尘%d笔", dustN)
	}
	posted, err := escpost.Observe(ctx, pool, "asset_disposal", scope, b.String())
	return posted, err
}
