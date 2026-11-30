// swaps.go —— mt5verify 拆件：SymbolParams swap 面读断言（工单#49219——
// mt5_swap_carry 假想卡纸判前提=swap 方向+量级；先实读符号值再判卡，
// 值本身不判 PASS/DIFF——expect=ok 只证读面通，方向量级由 detail 行供判）。
package main

import (
	"context"
	"fmt"

	mt5pb "o/internal/gen/mtapi/mt5"
)

// 候选 carry 品种集（票面钦定：XAUUSDm/USDJPYm/主要外汇对/BTCUSDm——
// repo 实认 EXR 方言符号；EURUSDm 为 majors 代表）。
var swapProbeSyms = []string{"XAUUSDm", "USDJPYm", "EURUSDm", "BTCUSDm"}

func verifySwaps(ctx context.Context) {
	for _, s := range swapProbeSyms {
		sym := s
		U("quotes", "SymbolParams.swap("+sym+")", "ok", func(c context.Context) (string, string) {
			r, err := mt5c.SymbolParams(c, &mt5pb.SymbolParamsRequest{Id: token, Symbol: sym})
			st, _ := status(err, r.GetError(), r.GetResult() == nil)
			g := r.GetResult().GetSymbolGroup()
			if g == nil {
				return st, "SymbolGroup=nil"
			}
			return st, fmt.Sprintf("swapType=%s long=%.6g short=%.6g 3dSwap=%s contract=%.6g",
				g.GetSwapType(), g.GetSwapLong(), g.GetSwapShort(),
				g.GetThreeDaysSwap(), r.GetResult().GetSymbolInfo().GetContractSize())
		})
	}
}
