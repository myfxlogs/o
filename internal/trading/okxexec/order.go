package okxexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// APIError venue 业务层拒（envelope code≠0）——类型化供调用方按码定态
// （如 51603=Order does not exist→absent，禁字符串匹配）。SCode/SMsg 透内层
// data[0] 真实拒因（envelope code=1「All operations failed」只是壳——真码在里层，
// 实测 2026-10-24：余额不足报 code=1 壳+内层 51008）。
type APIError struct{ Code, Msg, SCode, SMsg string }

func (e *APIError) Error() string {
	if e.SCode != "" {
		return "okx code=" + e.Code + "/" + e.SCode + " msg=" + e.Msg + "/" + e.SMsg
	}
	return "okx code=" + e.Code + " msg=" + e.Msg
}

// OrderParams 下单入参（方言：tdMode=cash[spot]/cross[perp]；posSide=net 单向户）。
type OrderParams struct {
	InstID     string `json:"instId"`
	TdMode     string `json:"tdMode"`
	Side       string `json:"side"`    // buy|sell
	OrdType    string `json:"ordType"` // market|limit
	Sz         string `json:"sz"`
	Px         string `json:"px,omitempty"`
	ClOrdID    string `json:"clOrdId"`
	PosSide    string `json:"posSide,omitempty"`    // 双向户平腿：long|short（net 单向户空省）
	TgtCcy     string `json:"tgtCcy,omitempty"`     // spot 市价单 sz 口径：base_ccy|quote_ccy（市价买默认 quote_ccy——T-0042 根修；SWAP/FUTURES 不带）
	ReduceOnly bool   `json:"reduceOnly,omitempty"` // 平仓腿必置——防「反向单=新开仓」自欺
}

// PlaceOrder POST /trade/order——钱径事务单发；传输败上抛 httpStatusError
// （调用方接歧态势走 ResolveOrder 定真态，禁盲重试）。
func (c *Client) PlaceOrder(ctx context.Context, p OrderParams) (json.RawMessage, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return c.do(ctx, "POST", "/api/v5/trade/order", body)
}

// CancelOrder POST /trade/cancel-order——撤挂事务单发（ordId/clOrdId 二选一）。
func (c *Client) CancelOrder(ctx context.Context, instID, ordID, clOrdID string) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]string{"instId": instID, "ordId": ordID, "clOrdId": clOrdID})
	return c.do(ctx, "POST", "/api/v5/trade/cancel-order", body)
}

// OrderState clOrdId 定态三分支（okx-exec 契约：filled→成交录；live/partially→
// 确认轨；absent→同 clOrdId 可重试幂等键不新生成；查询亦败=unknown 禁补单）。
type OrderState string

const (
	StateFilled  OrderState = "filled"
	StateLive    OrderState = "live"
	StatePartial OrderState = "partially_filled"
	StateAbsent  OrderState = "absent"
	StateUnknown OrderState = "unknown" // 歧态势——禁补单，critical 面消费
)

// ResolveOrder GET /trade/order?instId&clOrdId 定真态；查询败→StateUnknown。
// 例外：51603 Order does not exist=确定的单未建（absent 语义——同 clOrdId 可重试
// 幂等键；真单 exec_id=2 实勘），非查询败。
func (c *Client) ResolveOrder(ctx context.Context, instID, clOrdID string) (OrderState, error) {
	st, _, _, _, _, err := c.ResolveOrderDetail(ctx, instID, clOrdID)
	return st, err
}

// ResolveOrderDetail 定真态+成交均价（T-0077：avgPx 落库锚——px 缺席=mtm/已
// 实现盈亏双断；签名增值不破坏旧口径）。
// ResolveOrderDetail 订单定态查询（state/avgPx/accFillSz——T-0107：accFillSz=
// venue 实填量唯一真源，spot=base 币量/衍生品=张数，禁拿下单请求量当成交记；
// 工单#11438 追加 fee/feeCcy——spot 卖腿 fee 在 quote(USDT)净收=毛额+fee(负)，
// 买腿 fee 在 base 不触 USDT 账；合约腿 fee 走 bills 域不消费本径）。
func (c *Client) ResolveOrderDetail(ctx context.Context, instID, clOrdID string) (OrderState, float64, float64, float64, string, error) {
	raw, err := c.Get(ctx, fmt.Sprintf("/api/v5/trade/order?instId=%s&clOrdId=%s", instID, clOrdID))
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Code == "51603" {
			return StateAbsent, 0, 0, 0, "", nil
		}
		return StateUnknown, 0, 0, 0, "", fmt.Errorf("resolve 查询败（歧态势禁补单）: %w", err)
	}
	var rows []struct {
		State     string `json:"state"`
		AvgPx     string `json:"avgPx"`
		AccFillSz string `json:"accFillSz"`
		Fee       string `json:"fee"`
		FeeCcy    string `json:"feeCcy"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return StateUnknown, 0, 0, 0, "", err
	}
	if len(rows) == 0 {
		return StateAbsent, 0, 0, 0, "", nil
	}
	px := ParseF(rows[0].AvgPx)
	fillSz := ParseF(rows[0].AccFillSz)
	fee := ParseF(rows[0].Fee)
	feeCcy := rows[0].FeeCcy
	switch rows[0].State {
	case "filled":
		return StateFilled, px, fillSz, fee, feeCcy, nil
	case "live":
		return StateLive, px, fillSz, fee, feeCcy, nil
	case "partially_filled":
		return StatePartial, px, fillSz, fee, feeCcy, nil
	default: // canceled/mmp_canceled 等→按 absent 消费语义由调用方判
		return OrderState(rows[0].State), px, fillSz, fee, feeCcy, nil
	}
}

// AccountConfig GET /account/config {posMode,acctLv}——posMode=双向户开仓腿
// posSide 装配依据（T-0040）；acctLv=账户模式闸（1 现货档=衍生品全拒 51010
// 实案——cross 腿预检据）。任一空值/读败上抛=调用方 fail-closed。
func (c *Client) AccountConfig(ctx context.Context) (posMode, acctLv string, err error) {
	raw, err := c.Get(ctx, "/api/v5/account/config")
	if err != nil {
		return "", "", err
	}
	var rows []struct {
		PosMode string `json:"posMode"`
		AcctLv  string `json:"acctLv"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) == 0 || rows[0].PosMode == "" || rows[0].AcctLv == "" {
		return "", "", fmt.Errorf("account config 读不回（fail-closed）: err=%v rows=%d", err, len(rows))
	}
	return rows[0].PosMode, rows[0].AcctLv, nil
}

// Leverage GET /account/leverage-info?instId=&mgnMode= → posSide 匹配行
// lever（双向户分腿各一档，net 户 posSide=net）。行缺/lever 非正上抛=
// 调用方 fail-closed（杠杆缺读不许猜——保证金预算算错=越仓）。
func (c *Client) Leverage(ctx context.Context, instID, mgnMode, posSide string) (float64, error) {
	raw, err := c.Get(ctx, fmt.Sprintf("/api/v5/account/leverage-info?instId=%s&mgnMode=%s", instID, mgnMode))
	if err != nil {
		return 0, err
	}
	var rows []struct {
		PosSide string `json:"posSide"`
		Lever   string `json:"lever"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return 0, fmt.Errorf("leverage-info 解析败: %w", err)
	}
	for _, r := range rows {
		if r.PosSide != posSide {
			continue
		}
		if lv := parseF(r.Lever); lv > 0 {
			return lv, nil
		}
	}
	return 0, fmt.Errorf("leverage-info %s/%s/%s 行缺或 lever 非正（rows=%d）", instID, mgnMode, posSide, len(rows))
}

func parseF(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// ParseF venue 数字串解析壳（台账装配层消费）。
func ParseF(s string) float64 { return parseF(s) }

// TerminalInstErr instrument 终局拒判（T-0142/D-0022 同域实案——SHEIN/
// CSOPSKHYNIX2L 股权永续 catalog-live 但下单 51001，lifecycle 事件续试风暴
// 256 拒/5min）：venue 拒语=终局事实。终局码域=instrument 不存在/暂停/过期族：
//
//	51001 Instrument ID doesn't exist（区域/资质门拒语——本户不可交易终局）；
//	51003 Instrument ID 已过期或暂停交易。
//
// 51000 不入（参数族——clOrdId 连字符先例=参数 bug 非标的终局，误伤面大）。
// 黑名单只对 instrument 级不波及同 venue 他标的（票面禁线）。
func TerminalInstErr(err error) bool {
	var ae *APIError
	if !errorsAs(err, &ae) {
		return false
	}
	// 内层真码同判（T-0145 返修①——/trade/order 终局拒信封 code=1「All
	// operations failed」壳+data[0].sCode=51001 真因；只看信封码=结构性永假）。
	for _, c := range []string{ae.Code, ae.SCode} {
		switch c {
		case "51001", "51003":
			return true
		}
	}
	return false
}

// errorsAs 薄壳（errors.As 注入面——本文件不直引 errors 包重复名）。
func errorsAs(err error, target any) bool { return errors.As(err, target) }
