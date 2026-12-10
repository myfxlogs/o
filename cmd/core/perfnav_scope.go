// perfnav_scope.go —— O-100003 B1 scope/价解析件：capscope.
// Index→perfnav.ScopeFunc（lifecycle 值域同名直通，未登记=
// Registered=false→collector 落 pending 列示不计 fail-closed）；
// indexPxFor→PriceFunc（asset→"<ASSET>-USDT" OKX 指数键，非 okx
// 腿/无价=ok=false——active 腿缺价→完备性闸② rejected 不绕闸）。
package main

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"o/internal/ledger/perfnav"
	"o/internal/platform/capscope"
)

func perfnavScopeFn(idx *capscope.Index) perfnav.ScopeFunc {
	return func(accountID string) perfnav.ScopeView {
		if idx == nil {
			return perfnav.ScopeView{}
		}
		sc, ok := idx.Resolve(accountID)
		if !ok {
			return perfnav.ScopeView{}
		}
		return perfnav.ScopeView{
			State:      perfnav.ScopeState(sc.Lifecycle),
			Deployable: sc.Included(capscope.IncludeDeployableCapital),
			Registered: true,
		}
	}
}

// scopeStateOf MissingLeg 用 scope 态——未登记按 active 声明
// （缺腿账户多为在册活跃面；未登记=待定不闸——列示面）。
func scopeStateOf(idx *capscope.Index, accountID string) perfnav.ScopeState {
	if idx == nil {
		return perfnav.ScopePending
	}
	if sc, ok := idx.Resolve(accountID); ok {
		return perfnav.ScopeState(sc.Lifecycle)
	}
	return perfnav.ScopePending
}

// perfnavPxFn 估值价解析——OKX index-tickers 现拉（indexPxFor
// 60s TTL 单飞在 cmd 装配层）；asset→"<ASSET>-USDT" 现货指数
// 键；非 okx 腿/无价=ok=false（active 腿 PriceUSD=nil→闸②
// rejected_incomplete——collector 不绕闸自估）。
func (c coreService) perfnavPxFn() perfnav.PriceFunc {
	return func(venue, accountID, asset string) (perfnav.PriceQuote, bool) {
		if venue != "okx" || ccyIdxPx.Load() == nil {
			return perfnav.PriceQuote{}, false
		}
		fn, _ := ccyIdxPx.Load().(func(context.Context, string) (float64, time.Time, error))
		if fn == nil {
			return perfnav.PriceQuote{}, false
		}
		instID := strings.ToUpper(asset) + "-USDT"
		px, at, err := fn(context.Background(), instID)
		if err != nil || px <= 0 {
			return perfnav.PriceQuote{}, false
		}
		r := new(big.Rat).SetFloat64(px)
		if r == nil {
			return perfnav.PriceQuote{}, false
		}
		return perfnav.PriceQuote{
			Px:     r,
			Source: fmt.Sprintf("okx_index_ticker:%s@%s", instID, at.UTC().Format(time.RFC3339)),
			TS:     at,
		}, true
	}
}
