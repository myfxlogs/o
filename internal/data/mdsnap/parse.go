package mdsnap

import (
	"encoding/json"
	"strconv"
	"time"
)

// parseF venue 数值串→float64（空串/坏形=error——缺值如实不落 0）。
func parseF(s string) (float64, error) {
	return strconv.ParseFloat(s, 64)
}

// tsMs venue 毫秒时戳串→time.Time（0/坏形=零值——调用方判缺席）。
func tsMs(s string) time.Time {
	ms, err := strconv.ParseInt(s, 10, 64)
	if err != nil || ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

// frameMsg WS 业务帧壳（event=订阅回执/error 非业务；arg.channel+instId
// 路由；data=载荷行数组——trades 一帧可多笔）。
type frameMsg struct {
	Event string `json:"event"`
	Arg   struct {
		Channel string `json:"channel"`
		InstID  string `json:"instId"`
	} `json:"arg"`
	Data []json.RawMessage `json:"data"`
}

// tradeRow trades 频道单笔（instId/tradeId/px/sz/side/ts——side=taker
// 方向 buy/sell；ts=venue ms）。
type tradeRow struct {
	instID  string
	tradeID string
	ts      time.Time
	px      float64
	sz      float64
	side    string
}

// parseTradesFrame trades data 行→tradeRow 集（坏行跳过计 parse_fail
// 不炸整帧——单笔坏形不误伤同帧好笔）。
func parseTradesFrame(raws []json.RawMessage) ([]tradeRow, int) {
	out := make([]tradeRow, 0, len(raws))
	bad := 0
	for _, raw := range raws {
		var d struct {
			InstID  string `json:"instId"`
			TradeID string `json:"tradeId"`
			Px      string `json:"px"`
			Sz      string `json:"sz"`
			Side    string `json:"side"`
			Ts      string `json:"ts"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			bad++
			continue
		}
		px, e1 := parseF(d.Px)
		sz, e2 := parseF(d.Sz)
		ts := tsMs(d.Ts)
		if e1 != nil || e2 != nil || ts.IsZero() || d.InstID == "" || d.TradeID == "" {
			bad++
			continue
		}
		out = append(out, tradeRow{instID: d.InstID, tradeID: d.TradeID, ts: ts,
			px: px, sz: sz, side: d.Side})
	}
	return out, bad
}

// books5Row books5 data 行（bids/asks=五档 [px,sz,liq,num] 原文数组——
// 快照存 jsonb 原文不蒸馏；ts=venue ms；缺档/坏形=拒入）。
type books5Row struct {
	instID string
	ts     time.Time
	bids   json.RawMessage
	asks   json.RawMessage
}

// parseBooks5Frame books5 data 行→books5Row（首行——books5 每帧一行；
// bids/asks 原文数组直存，五档完整性由 venue 频道语义担保；行内
// instId 与 arg.instId 不一致=异常帧拒）。
func parseBooks5Frame(argInstID string, raw json.RawMessage) (*books5Row, bool) {
	var d struct {
		InstID string          `json:"instId"`
		Bids   json.RawMessage `json:"bids"`
		Asks   json.RawMessage `json:"asks"`
		Ts     string          `json:"ts"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, false
	}
	ts := tsMs(d.Ts)
	if ts.IsZero() || len(d.Bids) == 0 || len(d.Asks) == 0 ||
		(d.InstID != "" && d.InstID != argInstID) {
		return nil, false
	}
	// 档数抽检——空数组/非标量形拒入（venue 语义外形不冒充快照）
	var bids, asks []json.RawMessage
	if json.Unmarshal(d.Bids, &bids) != nil || json.Unmarshal(d.Asks, &asks) != nil ||
		len(bids) == 0 || len(asks) == 0 {
		return nil, false
	}
	return &books5Row{instID: argInstID, ts: ts, bids: d.Bids, asks: d.Asks}, true
}
