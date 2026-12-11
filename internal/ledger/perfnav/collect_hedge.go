package perfnav

// collect_hedge.go —— net_group 对冲配对标记（O-100003 spec⑤
// SATS hedge 聚合——现货腿+SWAP 腿同组，防 attribution 两侧分计
// 误判 beta/edge）。配对规则：MTM 持仓腿（PriceSource 前缀
// venue_upl_mtm:）Asset=instId 取 '-' 前基币段，与现金/Earn 腿
// Asset 同币的现货侧存在→持仓腿+最大现货腿同组
// NetGroup="hedge:<base>"、NetRole=component（无 aggregate——
// 两腿皆真实持仓全额计费，组标签供 attribution net_group 维
// 聚合；gate⑧ component 无 aggregate=普通计费面放行）。现货侧
// 缺席=裸仓不标组（真持仓仍 standalone 计费——不猜对冲关系）。

import (
	"math/big"
	"strings"
)

// hedgeGroupPrefix net_group 命名空间——hedge:<base> 机读键。
const hedgeGroupPrefix = "hedge:"

// TagHedgeNetGroups 腿集原地标记对冲组（幂等——已标腿跳过）。
func TagHedgeNetGroups(legs []InputLeg) {
	// ① 现货侧资产集——无 '-' 的 asset=现金/库存币域（instId 必含
	// '-'）；qty>0 才作对冲现货锚（负残 artifact 不充当锚——负值
	// 腿自身仍计费只是不配对）。
	spotAssets := map[string]bool{}
	for _, l := range legs {
		if l.NetGroup != "" || strings.Contains(l.Asset, "-") {
			continue
		}
		if RatOrNil(l.AssetQty).Sign() > 0 {
			spotAssets[strings.ToUpper(l.Asset)] = true
		}
	}
	if len(spotAssets) == 0 {
		return
	}
	// ② MTM 持仓腿——仅空头腿（qty<0）配对：多头衍生品+现货
	// 同向=叠加非对冲；instId 基币段提取 "SATS-USDT-SWAP"→"SATS"。
	for i := range legs {
		l := &legs[i]
		if l.NetGroup != "" || !strings.HasPrefix(l.PriceSource, "venue_upl_mtm:") {
			continue
		}
		if RatOrNil(l.AssetQty).Sign() >= 0 {
			continue
		}
		base := strings.ToUpper(strings.SplitN(l.Asset, "-", 2)[0])
		if base == "" || !spotAssets[base] {
			continue
		}
		g := hedgeGroupPrefix + base
		l.NetGroup, l.NetRole = g, NetComponent
		// ③ 现货侧腿回填——同资产未组腿中 qty 最大绝对值者=主对冲
		// 现货侧（多账户同币腿只标主腿，余腿 standalone 不猜归属）。
		best := -1
		for j := range legs {
			c := &legs[j]
			if c.NetGroup != "" || !strings.EqualFold(c.Asset, base) ||
				strings.Contains(c.Asset, "-") {
				continue
			}
			if RatOrNil(c.AssetQty).Sign() <= 0 {
				continue
			}
			if best == -1 || absRatGt(c.AssetQty, legs[best].AssetQty) {
				best = j
			}
		}
		if best >= 0 {
			legs[best].NetGroup, legs[best].NetRole = g, NetComponent
		}
	}
}

// absRatGt |a|>|b|——*big.Rat 原值比较（nil=0 由 RatOrNil 归一）。
func absRatGt(a, b *big.Rat) bool {
	ar := new(big.Rat).Abs(new(big.Rat).Set(RatOrNil(a)))
	br := new(big.Rat).Abs(new(big.Rat).Set(RatOrNil(b)))
	return ar.Cmp(br) > 0
}
