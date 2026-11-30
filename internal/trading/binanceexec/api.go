// api.go —— SAPI 写径+权限面（O-50205 修法④ 自动申购执行件）：
// apiRestrictions 权限九宫格探针（修法0——enableSpotAndMarginTrading 缺席
// =立即 condreq 業主开权限）；DCI accounts 开户态闸（未开=condreq 请
// 业主 App 手动开一次，系统不代开）；subscribe 申购写径（params=钉死表
// id+orderId+depositAmount 三件——autoCompoundPlan 2026-10-07 已撤禁用）。
package binanceexec

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// APIPermissions GET /sapi/v1/account/apiRestrictions——key 权限九宫格
// 现读（修法0 探针：enableSpotAndMarginTrading=false=写径物理前提缺席）。
// 只读 GET 但属 SAPI 签名面。
func (c *Client) APIPermissions(ctx context.Context) (map[string]any, error) {
	raw, err := c.Get(ctx, "/sapi/v1/account/apiRestrictions", nil)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("apiRestrictions parse: %w", err)
	}
	return m, nil
}

// DCIAccountRow GET /sapi/v1/dci/product/accounts 行（开关/出入金权限格——
// enablePurchase=可申购旗；permitsUniversalTransfer/enableWithdrawals
// 在案不使用——业主令 withdrawals 恒关）。
func (c *Client) DCIAccounts(ctx context.Context) ([]map[string]any, error) {
	raw, err := c.Get(ctx, "/sapi/v1/dci/product/accounts", url.Values{
		"pageSize":  {"100"},
		"pageIndex": {"1"},
	})
	if err != nil {
		return nil, err
	}
	var env struct {
		List []map[string]any `json:"list"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("dci accounts parse: %w", err)
	}
	return env.List, nil
}

// DCISubscribeResp POST /sapi/v1/dci/product/subscribe 响应（purchaseStatus
// 定态回执——PENDING=受理在途，venue 异步成交；订阅无幂等键=歧态势禁补单
// 律消费点：timeout/5xx/conn-break 后必须先查 positions 定夺）。
type DCISubscribeResp struct {
	PurchaseStatus string `json:"purchaseStatus"`
	OrderID        string `json:"orderId"`
}

// DCISubscribe POST /sapi/v1/dci/product/subscribe——参数钉死表三件：
// id（产品 id 字符串）+ orderId（int64 产品行 orderId）+ depositAmount
// （按 purchaseDecimal 精度格式化的申购额串）。autoCompoundPlan 字段已撤
// ——禁止携带（钉死表）。
func (c *Client) DCISubscribe(ctx context.Context, id string, orderID int64, depositAmount string) (*DCISubscribeResp, error) {
	body := map[string]any{
		"id":            id,
		"orderId":       orderID,
		"depositAmount": depositAmount,
	}
	raw, err := c.Post(ctx, "/sapi/v1/dci/product/subscribe", nil, body)
	if err != nil {
		return nil, err
	}
	var r DCISubscribeResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("dci subscribe parse: %w", err)
	}
	return &r, nil
}

// FormatAmount 按 purchaseDecimal 精度格式化金额串（0=不截断；n=小数位
// 截断非四舍五入——申购额宁小勿大，同 min/max 闸序）。
func FormatAmount(v float64, decimals flexNum) string {
	d := 8
	if n, err := strconv.Atoi(strings.TrimSpace(string(decimals))); err == nil && n >= 0 && n <= 18 {
		d = n
	}
	pow := math.Pow10(d)
	v = math.Trunc(v*pow+1e-9) / pow // 截断非四舍五入（申购额宁小勿大——向上舍入=超额锁仓）
	s := strconv.FormatFloat(v, 'f', d, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "" || s == "-0" {
		s = "0"
	}
	return s
}

// NowMs venue ms 纪元现读（purchaseEndTime/settleDate 比对统一口径）。
func NowMs() int64 { return time.Now().UnixMilli() }
