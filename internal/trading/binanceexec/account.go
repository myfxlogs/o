// account.go —— GET /api/v3/account 现货账户余额（只读 Enable Reading
// 面——verify-then-write 验连判据同 okx 形：读成功=凭据有效）。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
)

// Account 现货余额表 asset→总额（free+locked——持仓量非可用量，
// 对账/NAV 口径用总额）。
func (c *Client) Account(ctx context.Context) (map[string]float64, error) {
	raw, err := c.Get(ctx, "/api/v3/account", nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Balances []struct {
			Asset  string          `json:"asset"`
			Free   json.RawMessage `json:"free"`
			Locked json.RawMessage `json:"locked"`
		} `json:"balances"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("account parse: %w", err)
	}
	out := map[string]float64{}
	for _, b := range resp.Balances {
		free, err1 := ParseF(b.Free)
		locked, err2 := ParseF(b.Locked)
		if err1 != nil || err2 != nil {
			continue // 单行形坏弃不毁全表（零值行天然跳过）
		}
		if v := free + locked; v != 0 {
			out[b.Asset] = v
		}
	}
	return out, nil
}
