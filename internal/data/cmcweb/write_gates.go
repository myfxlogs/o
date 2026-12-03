// write_gates.go —— 写面纯闸件（O-54612 拆件——行棘轮同业归位）：
// 参数机闸/diff 仲裁/快照解析/序列化助手——零 IO 纯函数簇,单测直打。
package cmcweb

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// posDiffMatch 快照 diff 仲裁：actual=post-pre 净量变,expected=+qty(open)/-qty(close)。
func posDiffMatch(pre, post, expected float64) bool {
	return abs((post-pre)-expected) <= writeSellQty
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// shortNetOf positions 快照 JSON→writeInstrument 净空仓量（Sell 正/Buy 负）。
func shortNetOf(raw string) float64 {
	var p struct {
		Positions []struct {
			InstrumentID string `json:"instrumentId"`
			Direction    string `json:"direction"`
			Quantity     string `json:"quantity"`
		} `json:"positions"`
	}
	var net float64
	if json.Unmarshal([]byte(raw), &p) != nil {
		return 0
	}
	for _, pos := range p.Positions {
		if pos.InstrumentID == writeInstrument {
			q := parseFloat(pos.Quantity)
			if pos.Direction == "Buy" {
				net -= q
			} else {
				net += q
			}
		}
	}
	return net
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func trimQty(q float64) string {
	s := fmt.Sprintf("%.8f", q)
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

// validateIntent 参数机闸 fail-closed（规格 §1.1 能力清单+spec 件②钦定：
// Sell 仅 open、Buy 仅 close 且 ≤当前空仓净量、单笔 ≤maxUnits、方向/数量/模式白名单）。
func validateIntent(in WriteIntent, shortNet, maxUnits float64) error {
	if in.IntentID == "" {
		return fmt.Errorf("intentId 缺")
	}
	if in.Quantity <= 0 {
		return fmt.Errorf("quantity 须>0")
	}
	if in.Quantity > maxUnits {
		return fmt.Errorf("quantity %.0f>单笔上限 %.0f（cmc.write.max_units）", in.Quantity, maxUnits)
	}
	switch in.Mode {
	case "open":
		if in.Direction != "Sell" {
			return fmt.Errorf("open 仅 Sell（裸开多永禁——业主令）")
		}
	case "close":
		if in.Direction != "Buy" {
			return fmt.Errorf("close 仅 Buy（netting 平仓=反向单实据#6）")
		}
		if in.CloseOrderID == "" {
			return fmt.Errorf("close 必携 closeOrderId（requestedOrderIdsToClose 归因字段实据#6）")
		}
		if in.Quantity > shortNet+writeSellQty {
			return fmt.Errorf("close 量 %.0f>当前空仓净量 %.0f（reduce-only 钉死）", in.Quantity, shortNet)
		}
	default:
		return fmt.Errorf("mode 白名单 open|close")
	}
	return nil
}

// validateArm armed 落账基础机闸（O-54615——空仓净量项延迟至触发拍,
// armed 期仓面可变现在判无义;direction+mode 同向唯一由 partial unique
// index 物理闸兜底非本件职责）。
func validateArm(in WriteIntent, maxUnits float64) error {
	if in.IntentID == "" {
		return fmt.Errorf("intentId 缺")
	}
	if in.Quantity <= 0 {
		return fmt.Errorf("quantity 须>0")
	}
	if in.Quantity > maxUnits {
		return fmt.Errorf("quantity %.0f>单笔上限 %.0f（cmc.write.max_units）", in.Quantity, maxUnits)
	}
	switch in.Mode {
	case "open":
		if in.Direction != "Sell" {
			return fmt.Errorf("open 仅 Sell（裸开多永禁——业主令）")
		}
	case "close":
		if in.Direction != "Buy" {
			return fmt.Errorf("close 仅 Buy（netting 平仓=反向单实据#6）")
		}
		if in.CloseOrderID == "" {
			return fmt.Errorf("close 必携 closeOrderId（requestedOrderIdsToClose 归因字段实据#6）")
		}
	default:
		return fmt.Errorf("mode 白名单 open|close")
	}
	return nil
}

// orderResp POST orders 响应形（实据#1 202 同步体）。
type orderResp struct {
	Order struct {
		OrderID        string `json:"orderId"`
		OrderStatus    string `json:"orderStatus"`
		FilledVWAP     string `json:"filledVWAP"`
		FilledQuantity string `json:"filledQuantity"`
	} `json:"order"`
	ErrorCode    string `json:"errorCode"`
	ErrorMessage string `json:"errorMessage"`
}
