// perfnav_collect.go —— O-100003 B1 collector 装配面：cap
// scope SSOT→ScopeFunc、indexPxFor→PriceFunc、六族 venue 活读
// 行→perfnav.Collect* 腿集+MissingLeg 显式列+StrikeRequest
// 装配（纯装配零写——测试面直调本件验腿集）。
package main

import (
	"context"
	"math/big"
	"time"

	"o/internal/ledger/perfnav"
	"o/internal/platform/capscope"
)

func (c coreService) perfnavAssembleReq(ctx context.Context,
	navDate, strikeNow time.Time, intraday bool) (perfnav.StrikeRequest, int, int, error) {
	scopes, serr := capscope.Load(ctx, c.pool)
	if serr != nil {
		// SSOT 读败=四态不可判——fail-closed：空腿+active 缺腿
		// 声明→rejected_incomplete（不静默按空集放行）。
		return perfnav.StrikeRequest{
			NavDate: navDate, StrikeTS: strikeNow, Intraday: intraday,
			EnumerationBasis: perfnav.EnumVenueDirect,
			Missing: []perfnav.MissingLeg{{
				ScopeState: perfnav.ScopeActive,
				Reason:     "capital_scope_read_failed:" + serr.Error(),
			}},
		}, 0, 1, nil
	}
	scopeFn := perfnavScopeFn(scopes)
	pxFn := c.perfnavPxFn()
	now := time.Now()

	var legs []perfnav.InputLeg
	var missing []perfnav.MissingLeg
	addMiss := func(accountID, reason string) {
		missing = append(missing, perfnav.MissingLeg{
			Venue: accountID, AccountID: accountID,
			ScopeState: scopeStateOf(scopes, accountID),
			Reason:     reason,
		})
	}

	// ── 族① 交易户现金腿（cashBal 口径——position 腿另计 upl
	// 不双计；eq−upl≈cashBal 恒等式在 venue 侧成立）──────────
	if c.perfnavReads.tradingBal == nil {
		addMiss("okx:trading", "read_absent:trading_bal")
	} else if rows, err := c.perfnavReads.tradingBal(ctx); err != nil {
		addMiss("okx:trading", "venue_read_failed:account_balance:"+err.Error())
	} else {
		cash := make([]perfnav.CashRow, 0, len(rows))
		for _, r := range rows {
			cash = append(cash, perfnav.CashRow{
				Venue: "okx", AccountID: "okx:trading",
				Ccy: r.Ccy, Qty: r.CashBal, TS: now})
		}
		ls, bad := perfnav.CollectCashLegs(cash, scopeFn, pxFn)
		legs = append(legs, ls...)
		for _, b := range bad {
			addMiss("okx:trading", "leg_parse_failed:"+b)
		}
	}

	// ── 族② funding 户现金腿 ──────────────────────────────
	if c.perfnavReads.fundingBal == nil {
		addMiss("okx:funding", "read_absent:funding_bal")
	} else if rows, err := c.perfnavReads.fundingBal(ctx); err != nil {
		addMiss("okx:funding", "venue_read_failed:asset_balances:"+err.Error())
	} else {
		cash := make([]perfnav.CashRow, 0, len(rows))
		for _, r := range rows {
			cash = append(cash, perfnav.CashRow{
				Venue: "okx", AccountID: "okx:funding",
				Ccy: r.Ccy, Qty: r.Bal, TS: now})
		}
		ls, bad := perfnav.CollectCashLegs(cash, scopeFn, pxFn)
		legs = append(legs, ls...)
		for _, b := range bad {
			addMiss("okx:funding", "leg_parse_failed:"+b)
		}
	}

	// ── 族③ Earn savings 腿——面分裂（O-100003 B2+CTO②裁）：
	// intraday shadow=earn_bal:<ccy> 裸库存腿（amt 单字段已含
	// pendingAmt；earnings lifetime 不入腿）；official=epoch
	// recon 面——逐 ccy lending-history+bills 流证据→闭环 recon
	// →earn_principal/earn_accrual 成对腿（库存腿与 recon 腿
	// 同组并存=组级闸违例，故 official 面不产 earn_bal 腿）。
	if c.perfnavReads.earnBal == nil {
		addMiss("okx:earn", "read_absent:earn_bal")
	} else if rows, err := c.perfnavReads.earnBal(ctx); err != nil {
		addMiss("okx:earn", "venue_read_failed:savings_balance:"+err.Error())
	} else if intraday {
		er := make([]perfnav.EarnRow, 0, len(rows))
		for _, r := range rows {
			er = append(er, perfnav.EarnRow{
				Venue: "okx", AccountID: "okx:earn",
				Ccy: r.Ccy, Amt: r.Amt, TS: now})
		}
		ls, bad := perfnav.CollectEarnLegs(er, scopeFn, pxFn)
		legs = append(legs, ls...)
		for _, b := range bad {
			addMiss("okx:earn", "leg_parse_failed:"+b)
		}
	} else {
		legs = append(legs, c.perfnavEarnOfficialLegs(ctx, navDate, now,
			rows, scopeFn, pxFn, addMiss)...)
	}

	// ── 族④ SWAP/FUTURES 持仓腿（MTM 形——AssetQty=pos 敞口，
	// PriceUSD=upl×ccyUSD/pos 每合约 MTM 作价）──────────────
	if c.posLive == nil {
		addMiss("okx:trading", "read_absent:positions")
	} else if rows, err := c.posLive(ctx); err != nil {
		addMiss("okx:trading", "venue_read_failed:positions:"+err.Error())
	} else {
		pr := make([]perfnav.PositionRow, 0, len(rows))
		for _, p := range rows {
			pr = append(pr, perfnav.PositionRow{
				Venue: "okx", AccountID: "okx:trading",
				InstID: p.InstID, PosID: p.PosID, Pos: p.Pos,
				PosSide: p.PosSide, SettleCcy: p.Ccy, Upl: p.Upl, TS: now})
		}
		ls, bad := perfnav.CollectPositionLegs(pr, scopeFn, pxFn)
		legs = append(legs, ls...)
		for _, b := range bad {
			addMiss("okx:trading", "leg_parse_failed:"+b)
		}
	}

	// ── 族⑤ DCD 在持单腿（live+pending_settle+pending_redeem
	// 三态——pending_* 结算间隙防 NAV 闪断；settled/redeemed
	// 现金链承接不产腿）───────────────────────────────────
	if c.perfnavReads.dcdAll == nil {
		addMiss("okx:dcd", "read_absent:dcd_orders")
	} else if ords, err := c.perfnavReads.dcdAll(ctx); err != nil {
		addMiss("okx:dcd", "venue_read_failed:dcd_orders:"+err.Error())
	} else {
		dr := make([]perfnav.DcdRow, 0, len(ords))
		for _, od := range ords {
			dr = append(dr, perfnav.DcdRow{
				Venue: "okx", AccountID: "okx:dcd",
				OrdID: od.OrdID, State: od.State,
				NotionalCcy: od.NotionalCcy, NotionalSz: od.NotionalSz,
				TS: now})
		}
		ls, bad := perfnav.CollectDcdLegs(dr, scopeFn, pxFn)
		legs = append(legs, ls...)
		for _, b := range bad {
			addMiss("okx:dcd", "leg_parse_failed:"+b)
		}
	}

	// ── 族⑥ MT5 户权益腿（mt5eq:<account> 单 equity——margin
	// 账 equity 已净额化含浮动盈亏；roster 差集=读败户显式
	// MissingLeg 不静默缺席）─────────────────────────────
	mt5Miss := c.perfnavMt5Legs(ctx, scopes, scopeFn, &legs)
	missing = append(missing, mt5Miss...)

	// ── net_group 对冲配对（spec⑤ SATS hedge——空头 MTM 腿+同币
	// 现货腿同组标记，attribution net_group 维聚合源；无 aggregate
	// 两腿全额计费）─────────────────────────────────────
	perfnav.TagHedgeNetGroups(legs)

	// ── 份额存量+基准版本键 ────────────────────────────────
	// shadow 引最新 shadow 基准；official 无 official 基准=
	// BaselineID 空→完备性闸⑥ rejected_incomplete（诚实候批）。
	var baselineID string
	var baselineStatus perfnav.BaselineStatus
	var units *big.Rat
	if intraday {
		if b, berr := perfnav.LatestBaselineByStatus(ctx, c.pool,
			perfnav.BaselineShadow); berr == nil && b != nil {
			baselineID, baselineStatus = b.BaselineID, b.Status
			units, _ = perfnav.OutstandingUnits(ctx, c.pool, b.BaselineID, navDate)
		}
	} else if b, berr := perfnav.LatestBaselineByStatus(ctx, c.pool,
		perfnav.BaselineOfficial); berr == nil && b != nil {
		baselineID, baselineStatus = b.BaselineID, b.Status
		units, _ = perfnav.OutstandingUnits(ctx, c.pool, b.BaselineID, navDate)
	}
	// 基准缺席/份额读败——units 置 1e-9 让闸③产 units_nonpositive
	// 显式缺腿（不静默按 0 份额算 nav=+Inf 形）。
	if units == nil {
		units = big.NewRat(1, 1000000000)
	}

	strikeTS := strikeNow
	if !intraday {
		strikeTS = navDate // official StrikeTS=日界 UTC00:00 钉死（闸⓪）
	}
	req := perfnav.StrikeRequest{
		NavDate: navDate, StrikeTS: strikeTS,
		ScopeVersion:     "capscope-ssot",
		EnumerationBasis: perfnav.EnumVenueDirect,
		BaselineID:       baselineID, BaselineStatus: baselineStatus,
		Legs: legs, Missing: missing,
		// Earn 应计未实现额——earnings=lifetime 累计非未兑付余额，
		// 重建链（B2 earnscan+lending-history）未接线前显式列
		// unresolved 不盲加不置零。
		UnresolvedAccruedItems: []string{"earn_accrual_recon_pending:O-100003-B2"},
		UnitsOutstanding:       units,
		Intraday:               intraday,
		ValuationConf:          "medium",
	}
	return req, len(legs), len(missing), nil
}

// perfnavMt5Legs MT5 权益腿族——roster 逐户对拍：mt5Live 成功集
