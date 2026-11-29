package okxexec

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Bill /account/bills 行（venue 账单——funding 实收/手续费记账源，T-0044）。
// subType 口径（官方 docs-v5 核证）：173 资金费支出/174 资金费收入；
// fee 正=返佣、负=扣除；balChg 正=余额增。sz 合约=张。
// O-39310：OrdID/ClOrdID=判别键——venue 侧 bot/手动单 vs O 自执行单
// （fin_order_leg.cl_ord_id 已记）的分野素材；Raw=整行载荷（法证面——
// fin_venue_bill.raw 存 '{}' 病灶根修，ordId/clOrdId/fillTime 等不丢）。
type Bill struct {
	BillID   string
	Type     string
	SubType  string
	InstID   string
	InstType string
	Ccy      string
	TsMs     int64
	BalChg   float64
	Fee      float64
	Pnl      float64
	Sz       float64
	Px       float64
	OrdID    string
	ClOrdID  string
	Raw      json.RawMessage
}

// Bills GET /account/bills（instType 过滤，新→旧序，limit=100/页）。
// afterBillID 非空=取该账单之前（更旧）一页——分页游标。
func (c *Client) Bills(ctx context.Context, instType, afterBillID string) ([]Bill, error) {
	q := "/api/v5/account/bills?limit=100"
	if instType != "" {
		q += "&instType=" + instType // T-0160 ③空串=无过滤全谱（ASSET 非法参 51000 实证；O-33362 取证注：dcd 现金腿不在此口——实在 /asset/bills type 160-163）
	}
	if afterBillID != "" {
		q += "&after=" + afterBillID
	}
	raw, err := c.Get(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("bills 拉取: %w", err)
	}
	var data []json.RawMessage // Get/do 已剥信封——raw=data 数组本体
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("bills 解析: %w", err)
	}
	out := make([]Bill, 0, len(data))
	for _, rr := range data {
		var r struct {
			BillID   string `json:"billId"`
			Type     string `json:"type"`
			SubType  string `json:"subType"`
			InstID   string `json:"instId"`
			InstType string `json:"instType"`
			Ccy      string `json:"ccy"`
			Ts       string `json:"ts"`
			BalChg   string `json:"balChg"`
			Fee      string `json:"fee"`
			Pnl      string `json:"pnl"`
			Sz       string `json:"sz"`
			Px       string `json:"px"`
			OrdID    string `json:"ordId"`
			ClOrdID  string `json:"clOrdId"`
		}
		if err := json.Unmarshal(rr, &r); err != nil {
			return nil, fmt.Errorf("bills 行解析: %w", err)
		}
		b := Bill{BillID: r.BillID, Type: r.Type, SubType: r.SubType, InstID: r.InstID,
			InstType: r.InstType, Ccy: r.Ccy, TsMs: int64(parseF(r.Ts)),
			BalChg: parseF(r.BalChg), Fee: parseF(r.Fee), Pnl: parseF(r.Pnl),
			Sz: parseF(r.Sz), Px: parseF(r.Px), OrdID: r.OrdID, ClOrdID: r.ClOrdID,
			Raw: rr}
		if b.BillID == "" {
			return nil, fmt.Errorf("bills 行缺 billId——禁无名账单入账")
		}
		out = append(out, b)
	}
	return out, nil
}

// AssetBill /asset/bills 行（funding 户账单——O-46391 采集面；响应形
// {billId,ccy,bal,balChg,notes,ts,type}——无 instId/subType/ordId 域，
// notes 人读标禁作机器判据分型只认 type）。type 真户实测枚举：
// 1=Deposit/2=Withdrawal（deposit/withdraw 专属径已簿——本面显式排除）、
// 75=Simple Earn subscription/76=Simple Earn redemption、
// 130=Received from trading/131=Transferred to trading、
// 160-163=Dual Investment 产品腿（dcdrecon 簿记面在 okx:dcd 户）。
type AssetBill struct {
	BillID string
	Ccy    string
	TsMs   int64
	Bal    float64
	BalChg float64
	Type   string
	Notes  string
	Raw    json.RawMessage
}

// AssetBills GET /api/v5/asset/bills（新→旧序，limit=100/页；无 instType
// 参——funding 户账单流唯一口）。afterBillID 非空=取该账单之前（更旧）一页。
func (c *Client) AssetBills(ctx context.Context, afterBillID string) ([]AssetBill, error) {
	q := "/api/v5/asset/bills?limit=100"
	if afterBillID != "" {
		q += "&after=" + afterBillID
	}
	raw, err := c.Get(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("asset bills 拉取: %w", err)
	}
	var data []json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("asset bills 解析: %w", err)
	}
	out := make([]AssetBill, 0, len(data))
	for _, rr := range data {
		var r struct {
			BillID string          `json:"billId"`
			Ccy    string          `json:"ccy"`
			Bal    string          `json:"bal"`
			BalChg string          `json:"balChg"`
			Ts     string          `json:"ts"`
			Type   json.RawMessage `json:"type"`
			Notes  string          `json:"notes"`
		}
		if err := json.Unmarshal(rr, &r); err != nil {
			return nil, fmt.Errorf("asset bills 行解析: %w", err)
		}
		b := AssetBill{BillID: r.BillID, Ccy: r.Ccy, TsMs: int64(parseF(r.Ts)),
			Bal: parseF(r.Bal), BalChg: parseF(r.BalChg),
			Type: strings.Trim(string(r.Type), `"`), Notes: r.Notes, Raw: rr}
		if b.BillID == "" {
			return nil, fmt.Errorf("asset bills 行缺 billId——禁无名账单入账")
		}
		out = append(out, b)
	}
	return out, nil
}
