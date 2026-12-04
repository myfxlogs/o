// instcensus_plan.go —— venue 新品普查判定面（O-60810）：目录集→base
// 聚合/资产类判别/名册对拍/reported 档幂等——纯函数零 IO，回放闸夹具
// 全在本件（8 月窗 XAAPL 系阳性夹具钦定验收面）。
package instcensus

import (
	"sort"
	"strings"
)

// baseInfo 单 base 聚合视图——证据 instId 集+成员 instCategory 集
// （spot/swap 同 base 类目应一致；不一致时 assetClass 取最高新颖档）。
type baseInfo struct {
	insts []string
	cats  map[string]bool
}

// frame 待落件帧（plan 产物——fire 前确定性排序已定）。
type frame struct {
	venue, base, class string
	tier               int
	insts              []string
}

// buildCensus SWAP∪SPOT instId 集→base 聚合（USDT 键域目录——quote 变体
// 同 base 合流；instCategory 缺席成员不入 cats 不判死）。
func buildCensus(sw, sp map[string]bool, cats map[string]string) map[string]*baseInfo {
	out := map[string]*baseInfo{}
	add := func(inst string) {
		b := baseOf(inst)
		if b == "" {
			return
		}
		bi := out[b]
		if bi == nil {
			bi = &baseInfo{cats: map[string]bool{}}
			out[b] = bi
		}
		bi.insts = append(bi.insts, inst)
		if c := cats[inst]; c != "" {
			bi.cats[c] = true
		}
	}
	for inst := range sw {
		add(inst)
	}
	for inst := range sp {
		add(inst)
	}
	return out
}

// candidateScopes 不在册候选 scope 集（reported 对账只查候选——在册面
// 永不升件无需档）。
func candidateScopes(census map[string]*baseInfo, reg map[string]bool) []string {
	var scopes []string
	for b := range census {
		if !reg[b] {
			scopes = append(scopes, scopeOf("okx", b))
		}
	}
	sort.Strings(scopes)
	return scopes
}

// planFrames 名册对拍+升档幂等判定——产出确定性序帧列（tier 降序、
// base 升序：新资产类先落）。reported[scope]>=tier=已报同档/高档→
// 静默（同 inst 一帧；降档不续帧——只升不降）。
func planFrames(census map[string]*baseInfo, reg map[string]bool, reported map[string]int) []frame {
	var bases []string
	for b := range census {
		bases = append(bases, b)
	}
	sort.Strings(bases)
	var out []frame
	for _, b := range bases {
		if reg[b] {
			continue
		}
		bi := census[b]
		class := assetClass(bi.cats)
		tier := tierKnown
		if !knownClasses[class] {
			tier = tierNewClass
		}
		if reported[scopeOf("okx", b)] >= tier {
			continue
		}
		insts := append([]string(nil), bi.insts...)
		sort.Strings(insts)
		if len(insts) > instEvidence {
			insts = insts[:instEvidence]
		}
		out = append(out, frame{venue: "okx", base: b, class: class, tier: tier, insts: insts})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].tier != out[j].tier {
			return out[i].tier > out[j].tier
		}
		return out[i].base < out[j].base
	})
	return out
}

// assetClass 资产类判词——venue instCategory 自判映射：3=权益/代币化
// 股票族（xStocks 现货 X 前缀+股票永续裸 ticker 同类目）→stock_token
// 升档；4=商品→commodity 已识类；未识值→cat_<n> 按新类升档；1/缺席
// →crypto。优先级=新颖度降序（3>未识>4>1）。
func assetClass(cats map[string]bool) string {
	if cats["3"] {
		return "stock_token"
	}
	var unk []string
	for c := range cats {
		if c != "" && c != "1" && c != "4" {
			unk = append(unk, c)
		}
	}
	if len(unk) > 0 {
		sort.Strings(unk)
		return "cat_" + unk[0]
	}
	if cats["4"] {
		return "commodity"
	}
	return "crypto"
}

// baseOf instId→产品基币（首个 '-'/'_' 前缀——BTC-USDT-SWAP/BTC-USDT/
// BTC-USD_261226/XAUT-USDG-…-P 同归 BTC/XAUT；无分隔符=整串）。
func baseOf(instId string) string {
	if i := strings.IndexAny(instId, "-_"); i > 0 {
		return instId[:i]
	}
	return instId
}

func scopeOf(venue, base string) string { return venue + ":" + base }
