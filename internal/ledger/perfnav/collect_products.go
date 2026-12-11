package perfnav

// collect_products.go —— B1 collector 产品腿装配面（O-100003）：
// DCD 双币赢/Earn savings 活期库存/MT5 户权益三族 venue 活读
// 归一行→InputLeg。腿形=CTO 2026-12-11 四裁落地：
//   ①DCD=dcd:<ordId> 每单一腿 standalone 本金币本金面
//     （notional_shadow+low→unresolved_valuation 显式列示）；
//   ②Earn=earn_bal:<ccy> amt 单字段（已含 pendingAmt——canon
//     ⑦锚，禁加 pendingAmt 双计；earnings lifetime 不入腿）；
//   ③MT5=mt5eq:<account> 单 equity 腿（margin 账 equity 已净额
//     化含浮动盈亏，拆品种=重复计）。
// 读件注入式同 collect.go——本件只产腿不写库。

import (
	"fmt"
	"math/big"
	"strings"
	"time"
)

// DcdRow DCD 在持单归一行（venue order-history 全谱行客户端
// 侧过滤后喂入——state 覆盖面见 dcdLiveStates）。
type DcdRow struct {
	Venue       string
	AccountID   string
	OrdID       string
	State       string // venue state 原值——dcdLiveStates 过滤面
	NotionalCcy string
	NotionalSz  string // 本金原值——ParseRat 解析
	TS          time.Time
}

// dcdLiveStates 腿态覆盖面——live+pending_settle+pending_redeem：
// pending_*=已到期结算款未入账间隙（type161/162 bill 落账秒~小时
// 延迟，2026-12-10 ordId=11856589 实测 ~95s），此窗腿消失=NAV
// 闪断；settled/redeemed 现金已由 bill→cashflow 链承接不产腿。
var dcdLiveStates = map[string]bool{
	"live": true, "pending_settle": true, "pending_redeem": true,
}

// CollectDcdLegs DCD 腿装配——每在持单一腿：Asset=notionalCcy
// AssetQty=notionalSz 本金面，ValuationModel=notional_shadow
// Confidence=low（ITM/OTM 兑付不确定——unresolved_valuation
// detail 列示不静默置零）；应计收益不入腿（live 单 yieldSz
// venue 不返——低估界=notional×absYield，FINDINGS 量化在案）。
func CollectDcdLegs(rows []DcdRow, scope ScopeFunc, px PriceFunc) ([]InputLeg, []string) {
	legs := make([]InputLeg, 0, len(rows))
	bad := []string{}
	for _, r := range rows {
		if !dcdLiveStates[strings.ToLower(strings.TrimSpace(r.State))] {
			continue // 非在持态=现金链承接面不产腿
		}
		qty, err := ParseRat(strings.TrimSpace(r.NotionalSz))
		if err != nil || qty == nil {
			bad = append(bad, fmt.Sprintf("%s/%s/dcd:%s notional=%q",
				r.Venue, r.AccountID, r.OrdID, r.NotionalSz))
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
			Venue: r.Venue, AccountID: r.AccountID, Asset: r.NotionalCcy,
			AssetQty: qty, SourceType: SrcVenueAPI, SourceTS: r.TS,
			LegKey: "dcd:" + r.OrdID, ScopeState: st,
			ValuationModel: ValNotionalShadow, Confidence: ConfLow,
			ScopeDeployable: sv.Deployable && st == ScopeActive,
		}
		if usdPeg[r.NotionalCcy] {
			leg.PriceUSD = big.NewRat(1, 1)
			leg.PriceSource = "usd_par"
		} else if px != nil {
			if q, ok := px(r.Venue, r.AccountID, r.NotionalCcy); ok {
				leg.PriceUSD = q.Px
				leg.PriceSource = q.Source
			}
		}
		legs = append(legs, leg)
	}
	return legs, bad
}

// EarnRow Earn savings 活期库存归一行（/finance/savings/balance
// 行——amt=本金面已含 pendingAmt，venue 实读全量）。
type EarnRow struct {
	Venue     string
	AccountID string
	Ccy       string
	Amt       string // amt 原值——ParseRat 解析
	TS        time.Time
}

// CollectEarnLegs Earn 库存腿装配——每 (venue,account,ccy) 一腿：
// LegKey="earn_bal:"+ccy（account_id 列已分账户——唯一键组不重
// 叠）；amt 单字段=本金面（earnings lifetime 累计不入腿——COS
// 裁定③；未实现应计走 recon/unresolved_accrued_income 面）。
func CollectEarnLegs(rows []EarnRow, scope ScopeFunc, px PriceFunc) ([]InputLeg, []string) {
	legs := make([]InputLeg, 0, len(rows))
	bad := []string{}
	for _, r := range rows {
		qty, err := ParseRat(strings.TrimSpace(r.Amt))
		if err != nil || qty == nil {
			bad = append(bad, fmt.Sprintf("%s/%s/earn:%s amt=%q",
				r.Venue, r.AccountID, r.Ccy, r.Amt))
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
			Venue: r.Venue, AccountID: r.AccountID, Asset: r.Ccy,
			AssetQty: qty, SourceType: SrcVenueAPI, SourceTS: r.TS,
			LegKey: "earn_bal:" + r.Ccy, ScopeState: st,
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

// Mt5EquityRow MT5 户权益归一行——margin 账 equity USD 已净额化
// 含浮动盈亏（venue 真相单值——拆品种=重复计或歪曲保证金会计，
// CTO 裁③）。
type Mt5EquityRow struct {
	Venue     string
	AccountID string
	EquityUSD string // equity 原值（USD 计）——ParseRat 解析
	TS        time.Time
}

// CollectMt5Legs MT5 权益腿装配——每账户一腿：LegKey=
// "mt5eq:"+accountID，Asset=USD AssetQty=equity PriceUSD=1
// usd_par，ValuationModel=venue_eq Confidence=high。
func CollectMt5Legs(rows []Mt5EquityRow, scope ScopeFunc) ([]InputLeg, []string) {
	legs := make([]InputLeg, 0, len(rows))
	bad := []string{}
	for _, r := range rows {
		qty, err := ParseRat(strings.TrimSpace(r.EquityUSD))
		if err != nil || qty == nil {
			bad = append(bad, fmt.Sprintf("%s/%s/mt5eq equity=%q",
				r.Venue, r.AccountID, r.EquityUSD))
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
		legs = append(legs, InputLeg{
			Venue: r.Venue, AccountID: r.AccountID, Asset: "USD",
			AssetQty: qty, PriceUSD: big.NewRat(1, 1),
			PriceSource: "usd_par",
			SourceType:  SrcVenueAPI, SourceTS: r.TS,
			LegKey: "mt5eq:" + r.AccountID, ScopeState: st,
			ValuationModel: ValVenueEq, Confidence: ConfHigh,
			ScopeDeployable: sv.Deployable && st == ScopeActive,
		})
	}
	return legs, bad
}
