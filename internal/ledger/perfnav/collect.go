package perfnav

// collect.go —— B1 collector 腿装配面（O-100003）：venue 活读归一行
// →InputLeg 全量明细。读件注入式——cmd/core 以 posLive/dcdLive/
// mt5Live/earnLive/fundingLive/indexPxFor 同源闭包喂入；读败由
// 调用侧转 MissingLeg 显式声明（fail-closed——缺腿= rejected_
// incomplete，禁半腿成账/假零）。本件只产腿不写库——落账走
// WriteStrike（B5 装配绑定闸在库层）。

import (
	"fmt"
	"math/big"
	"strings"
	"time"
)

// ScopeView collector 视角的 capital scope 解析结果——cmd/core
// 以 capscope.Index.Resolve+Included(IncludeNAV/Deployable)
// 填充；未登记/读败由调用侧决定 MissingLeg 还是 excluded 列示。
type ScopeView struct {
	State ScopeState // active/retired/excluded/pending——capspec
	//   lifecycle_state 直通（值域同名）
	Deployable bool // scope 级可部署资格（include_in_deployable_capital）
	Registered bool // capspec 命中与否——false=未登记（列示不猜）
}

// ScopeFunc 账户粒度 scope 解析注入件（nil=全部未登记列示——
// fail-closed 不静默计入）。
type ScopeFunc func(accountID string) ScopeView

// PriceQuote 估值价回包——Px=USD 价；Source=机读价源标识
// （spec bridge 逐行要素——例 "okx_index_ticker:BTC-USDT@ts"）；
// TS=价事实时点（陈旧判读锚）。
type PriceQuote struct {
	Px     *big.Rat
	Source string
	TS     time.Time
}

// PriceFunc 估值价解析注入件——(venue,account,asset)→价；
// ok=false=未定价（active 腿 PriceUSD=nil→完备性闸②
// rejected_incomplete——collector 不绕闸自估）。
type PriceFunc func(venue, accountID, asset string) (PriceQuote, bool)

// CashRow 归一现金余额读行——venue/account/ccy/qty/source_ts
// 四元组（qty=带号资产数量——负残 artifact 如实透传不裁剪，
// 增补③调零径在账本侧）。
type CashRow struct {
	Venue     string
	AccountID string
	Ccy       string
	Qty       string // venue 返文原值——ParseRat 解析，坏值=腿拒
	TS        time.Time
}

// usdPeg 现金腿 USD 锚定币——USDT/USDC/USD 价=1.0 口径
// （source="usd_par" 显式锚非行情猜——报价币本位恒等）。
var usdPeg = map[string]bool{"USDT": true, "USDC": true, "USD": true, "USDD": true}

// CollectCashLegs 现金腿装配——每 (venue,account,ccy) 一腿：
// LegKey="cash:<ccy>" 稳定语义键（无源生键——spec 允许面）；
// ValuationModel=spot_mark；scope 未登记→ScopeState=pending
// 列示不计（fail-closed）；qty 解析败→该腿跳过并计数返回
// （调用侧转 MissingLeg——不静默吞行）。
func CollectCashLegs(rows []CashRow, scope ScopeFunc, px PriceFunc) ([]InputLeg, []string) {
	legs := make([]InputLeg, 0, len(rows))
	bad := []string{}
	for _, r := range rows {
		qty, err := ParseRat(strings.TrimSpace(r.Qty))
		if err != nil || qty == nil {
			bad = append(bad, fmt.Sprintf("%s/%s/%s qty=%q", r.Venue, r.AccountID, r.Ccy, r.Qty))
			continue
		}
		sv := ScopeView{}
		if scope != nil {
			sv = scope(r.AccountID)
		}
		st := sv.State
		if !sv.Registered {
			st = ScopePending // 未登记=列示不计（fail-closed）
		}
		leg := InputLeg{
			Venue: r.Venue, AccountID: r.AccountID, Asset: r.Ccy,
			AssetQty: qty, SourceType: SrcVenueAPI, SourceTS: r.TS,
			LegKey: "cash:" + r.Ccy, ScopeState: st,
			ValuationModel: ValSpotMark, Confidence: ConfHigh,
			ScopeDeployable: sv.Deployable && st == ScopeActive,
		}
		if usdPeg[r.Ccy] {
			leg.PriceUSD = big.NewRat(1, 1)
			leg.PriceSource = "usd_par"
		} else if px != nil {
			if q, ok := px(r.Venue, r.AccountID, r.Ccy); ok {
				leg.PriceUSD = q.Px
				leg.PriceSource = q.Source
			}
		}
		legs = append(legs, leg)
	}
	return legs, bad
}

// CollectPositionLegs 合约持仓腿装配——SWAP/FUTURES/OPTION/
// MARGIN 行→腿：AssetQty=pos 带号（net 模式负=空头敞口——
// venue eq 口径原样）；估值走 markPx→px fallback 链由调用侧
// 预解析进 posPx（collector 不二次猜价）；LegKey="pos:"+
// instID+":"+posSide 源生键优先（position_ref/instId 族）。
type PositionRow struct {
	Venue     string
	AccountID string
	InstID    string
	InstType  string
	Pos       string // signed——原值透传
	PosSide   string
	Ccy       string // 结算币（保证金腿归属提示——USD 估值不混）
	MarkPx    string
	TS        time.Time
}

// CollectPositionLegs 持仓腿装配——qty 解析败计 bad 跳过；
// PriceUSD 优先调用侧预解 markPx（PositionRow.MarkPx 非空时
// 直接当价——maker 价源=venue mark 现成实证），空则走 px 件。
func CollectPositionLegs(rows []PositionRow, scope ScopeFunc, px PriceFunc) ([]InputLeg, []string) {
	legs := make([]InputLeg, 0, len(rows))
	bad := []string{}
	for _, r := range rows {
		qty, err := ParseRat(strings.TrimSpace(r.Pos))
		if err != nil || qty == nil || qty.Sign() == 0 {
			if err == nil && qty != nil && qty.Sign() == 0 {
				continue // 零仓行=venue 枚举噪声不产腿
			}
			bad = append(bad, fmt.Sprintf("%s/%s/%s pos=%q", r.Venue, r.AccountID, r.InstID, r.Pos))
			continue
		}
		sv := ScopeView{}
		if scope != nil {
			sv = scope(r.AccountID)
		}
		st := sv.State
		if !sv.Registered {
			st = ScopePending
		}
		leg := InputLeg{
			Venue: r.Venue, AccountID: r.AccountID, Asset: r.InstID,
			AssetQty: qty, SourceType: SrcVenueAPI, SourceTS: r.TS,
			LegKey:     "pos:" + r.InstID + ":" + r.PosSide,
			ScopeState: st, ValuationModel: ValSpotMark,
			Confidence: ConfHigh, ScopeDeployable: sv.Deployable && st == ScopeActive,
		}
		if r.MarkPx != "" {
			if p, err := ParseRat(strings.TrimSpace(r.MarkPx)); err == nil && p != nil {
				leg.PriceUSD = p
				leg.PriceSource = fmt.Sprintf("venue_mark_px:%s@%s", r.InstID, r.TS.UTC().Format(time.RFC3339))
			}
		}
		if leg.PriceUSD == nil && px != nil {
			if q, ok := px(r.Venue, r.AccountID, r.InstID); ok {
				leg.PriceUSD = q.Px
				leg.PriceSource = q.Source
			}
		}
		legs = append(legs, leg)
	}
	return legs, bad
}
