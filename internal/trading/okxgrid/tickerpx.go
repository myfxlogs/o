package okxgrid

import (
	"context"
	"fmt"
	"net/url"
)

// tickerRow 公共行情 ticker 行（/api/v5/market/ticker——公开端点
// 无需签名但同 Doer 传输不碍;协议面取证 2026-12-05:网格 algo 载荷
// 无市价字段,runPx=网格运行参考价非市价,出区间判据必须另取活价）。
type tickerRow struct {
	Last string `json:"last"`
}

// TickerPx 活价读件——/api/v5/market/ticker?instId= 的 last。
// 读败返 err 由调用方 fail-closed（判据缺=不可判不虚构同律）。
func (a *Adapter) TickerPx(ctx context.Context, instID string) (float64, error) {
	var out []tickerRow
	q := url.Values{"instId": {instID}}.Encode()
	if err := a.get(ctx, "/api/v5/market/ticker?"+q, &out); err != nil {
		return 0, err
	}
	if len(out) == 0 {
		return 0, fmt.Errorf("ticker %s 空data", instID)
	}
	px := parseF(out[0].Last)
	if px <= 0 {
		return 0, fmt.Errorf("ticker %s last=%q 非正数", instID, out[0].Last)
	}
	return px, nil
}
