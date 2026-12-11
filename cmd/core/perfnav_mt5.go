// perfnav_mt5.go —— O-100003 B1 MT5 腿族：mt5Live 成功集 vs
// roster 全集对拍——在册户未回读=venue 读败 MissingLeg 显式列
// （partial failure 不静默缺席=NAV 漏腿无证）。
package main

import (
	"context"
	"strconv"
	"time"

	"o/internal/ledger/perfnav"
	"o/internal/platform/capscope"
)

func (c coreService) perfnavMt5Legs(ctx context.Context,
	scopes *capscope.Index, scopeFn perfnav.ScopeFunc,
	legs *[]perfnav.InputLeg) []perfnav.MissingLeg {
	var out []perfnav.MissingLeg
	if c.mt5Live == nil {
		return out // 面缺席=零腿零声明（roster 空期正常态）
	}
	accts, err := c.mt5Live(ctx)
	if err != nil {
		out = append(out, perfnav.MissingLeg{
			ScopeState: perfnav.ScopePending,
			Reason:     "venue_read_failed:mt5_live:" + err.Error(),
		})
		return out
	}
	got := map[string]bool{}
	var rows []perfnav.Mt5EquityRow
	now := time.Now()
	for _, a := range accts {
		if a.Venue == "" || a.Login == "" {
			continue
		}
		acctID := a.Venue + ":" + a.Login
		got[acctID] = true
		rows = append(rows, perfnav.Mt5EquityRow{
			Venue: a.Venue, AccountID: acctID,
			EquityUSD: strconv.FormatFloat(a.Equity, 'f', -1, 64), TS: now})
	}
	ls, bad := perfnav.CollectMt5Legs(rows, scopeFn)
	*legs = append(*legs, ls...)
	for _, b := range bad {
		out = append(out, perfnav.MissingLeg{
			ScopeState: perfnav.ScopePending,
			Reason:     "leg_parse_failed:" + b,
		})
	}
	// roster 差集——在册户未回读=venue 读败显式列（不静默缺腿）。
	for _, ra := range mt5RosterAccounts(ctx, c.pool) {
		if !got[ra.accountID] {
			out = append(out, perfnav.MissingLeg{
				Venue: ra.accountID, AccountID: ra.accountID,
				ScopeState: scopeStateOf(scopes, ra.accountID),
				Reason:     "venue_read_failed:mt5_account_absent",
			})
		}
	}
	return out
}

// perfnavScopeFn capscope.Index→perfnav.ScopeFunc——lifecycle_state
// 值域与 ScopeState 同名直通；未登记=Registered=false（collector
