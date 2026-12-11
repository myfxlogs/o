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

// UsdPegAsset USD 锚定币判据导出面——cmd 侧腿计价同源引用
// （防 usdPeg 双源漂移）。
func UsdPegAsset(ccy string) bool { return usdPeg[ccy] }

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

// CollectPositionLegs 衍生品持仓腿装配——SWAP/FUTURES/OPTION/
// MARGIN 行→MTM 腿（CTO 2026-12-11 B1 裁：腿的经济值=MTM=upl，
// 名义敞口非财富；嵌名义=对冲现货腿双计）：
//   - AssetQty=pos 带号合约数（qty 维=仓敞口语义——net_group
//     对冲聚合存在意义=敞口对消归因，禁压成 upl 额）；
//   - PriceUSD=upl×settleCcyUSD/pos（每合约 MTM 作价——price
//     语义非市价，PriceSource="venue_upl_mtm" 显式标签化解，
//     下游按标签消费不并按市价读）；腿值恒=upl×ccyUSD；
//   - settleCcy→USD：usdPeg 币=1，余走 px 件；价缺=PriceUSD
//     nil→完备性闸② rejected_incomplete（fail-closed 不绕闸）；
//   - upl 空/坏值=解析败计 bad（venue 在持行 upl 必有——缺席
//     =方言异常显式列不静默当零）。
//
// LegKey="pos:"+posID 源生键优先（venue 仓位号唯一），posID
// 缺席回退 "pos:"+instID+":"+posSide。
type PositionRow struct {
	Venue     string
	AccountID string
	InstID    string
	PosID     string // venue 仓位号（源生键优先）
	Pos       string // signed 合约数——原值透传
	PosSide   string
	SettleCcy string // upl 币域（结算/保证金币）
	Upl       string // 未实现盈亏原值（settleCcy 带号）
	TS        time.Time
}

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
		upl, err := ParseRat(strings.TrimSpace(r.Upl))
		if err != nil || upl == nil {
			bad = append(bad, fmt.Sprintf("%s/%s/%s upl=%q", r.Venue, r.AccountID, r.InstID, r.Upl))
			continue
		}
		ccyUSD := big.NewRat(1, 1)
		if !usdPeg[r.SettleCcy] {
			if px == nil {
				bad = append(bad, fmt.Sprintf("%s/%s/%s settle_ccy=%s 无价源", r.Venue, r.AccountID, r.InstID, r.SettleCcy))
				continue
			}
			q, ok := px(r.Venue, r.AccountID, r.SettleCcy)
			if !ok || q.Px == nil {
				bad = append(bad, fmt.Sprintf("%s/%s/%s settle_ccy=%s 未定价", r.Venue, r.AccountID, r.InstID, r.SettleCcy))
				continue
			}
			ccyUSD = q.Px
		}
		sv := ScopeView{}
		if scope != nil {
			sv = scope(r.AccountID)
		}
		st := sv.State
		if !sv.Registered {
			st = ScopePending
		}
		key := "pos:" + r.InstID + ":" + r.PosSide
		if strings.TrimSpace(r.PosID) != "" {
			key = "pos:" + strings.TrimSpace(r.PosID)
		}
		// 每合约 MTM 作价：upl(settleCcy)×ccyUSD ÷ pos(合约)——
		// pos 带号约掉，腿值恒=upl×ccyUSD（pos=0 行上方已滤）。
		perContract := new(big.Rat).Mul(upl, ccyUSD)
		perContract.Quo(perContract, qty)
		legs = append(legs, InputLeg{
			Venue: r.Venue, AccountID: r.AccountID, Asset: r.InstID,
			AssetQty: qty, PriceUSD: perContract,
			PriceSource: fmt.Sprintf("venue_upl_mtm:%s@%s", r.InstID, r.TS.UTC().Format(time.RFC3339)),
			SourceType:  SrcVenueAPI, SourceTS: r.TS,
			LegKey: key, ScopeState: st, ValuationModel: ValSpotMark,
			Confidence: ConfHigh, ScopeDeployable: sv.Deployable && st == ScopeActive,
		})
	}
	return legs, bad
}
