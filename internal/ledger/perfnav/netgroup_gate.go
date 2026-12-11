package perfnav

import (
	"math/big"
	"sort"
	"strings"
)

// netgroup_gate.go —— net_group aggregate/component 一致性闸
// （O-100003 B4——aggregate/component 停靠项全量）：
//   - 同 net_group scope_state 必须一致（混态=结构歧义）；
//   - aggregate 至多一条（多 aggregate=归属歧义）；
//   - aggregate 存在时 component 不计费（dedupAndScope 已决），
//     但 aggregate 非 active 且组内有 component=不得静默整组
//     计 0——MissingLeg 显式缺口；
//   - aggregate active 且有 component：逐 asset 核
//     aggregate qty/liability_qty == Σcomponent（aggQtyTol=
//     1e-8 展示量子恒等式容差）——不等=结构声明与腿集矛盾
//     →MissingLeg。
// 违例一律 MissingLeg→rejected_incomplete（official/shadow
// 同闸——探索面不豁免结构性矛盾）。

// aggQtyTol aggregate↔Σcomponent 恒等式容差=1e-8（与展示量子/
// anchorRhoTol 同阶——NUMERIC(38,18) 落账截断严格上界内）。
var aggQtyTol = RatMust("0.00000001")

// netGroupGate net_group 组级一致性判据——返回 MissingLeg 列表
// （空=全过）。入参=全量腿（含非 active 列示腿——scope 一致性
// 判据须看全组成员）。
func netGroupGate(legs []InputLeg) []MissingLeg {
	groups := map[string][]InputLeg{}
	var keys []string
	for _, l := range legs {
		g := strings.TrimSpace(l.NetGroup)
		if g == "" {
			continue
		}
		if _, ok := groups[g]; !ok {
			keys = append(keys, g)
		}
		groups[g] = append(groups[g], l)
	}
	sort.Strings(keys) // MissingLegs 序确定性
	var out []MissingLeg
	for _, g := range keys {
		ms := groups[g]
		rep := ms[0]
		miss := func(reason string) {
			out = append(out, MissingLeg{
				Venue: rep.Venue, AccountID: rep.AccountID, Asset: rep.Asset,
				ScopeState: rep.ScopeState, Reason: reason,
			})
		}
		// ① scope_state 组内一致
		mixed := false
		for _, m := range ms[1:] {
			if m.ScopeState != ms[0].ScopeState {
				mixed = true
				break
			}
		}
		if mixed {
			miss("net_group_scope_mixed:" + g)
			continue
		}
		var aggs, comps []InputLeg
		for _, m := range ms {
			switch m.NetRole {
			case NetAggregate:
				aggs = append(aggs, m)
			case NetComponent:
				comps = append(comps, m)
			}
		}
		if len(aggs) == 0 {
			continue // 无 aggregate=普通腿组（component 无聚合兜底时照常计费）
		}
		if len(aggs) > 1 {
			miss("net_group_multi_aggregate:" + g)
			continue
		}
		agg := aggs[0]
		// ② aggregate 非 active+component 在=静默整组计 0 禁——
		// component 被 hasAgg 抑制计费而 aggregate 又不计入，
		// 组净贡献归零无任何 MissingLeg/证据面。
		if agg.ScopeState != ScopeActive && len(comps) > 0 {
			miss("net_group_aggregate_inactive:" + g)
			continue
		}
		if len(comps) == 0 || agg.ScopeState != ScopeActive {
			continue // 无 component 可对账；inactive 单腿组=普通 scope 列示
		}
		// ③ 组级恒等式：aggregate qty/liability == Σ全组 component
		// （asset 标签允许后缀变体——DCD 实证 aggregate=BTC-DCD、
		// component=BTC-DCD-a/b/c；恒等式核「聚合声明=构成件合计」
		// 不核标签全等。跨资产混组会使 qty 维度本身无义——恒等式
		// 天然 fail-closed）。
		var sumQty, sumLiab *big.Rat
		for _, c := range comps {
			sumQty = RatAdd(sumQty, c.AssetQty)
			sumLiab = RatAdd(sumLiab, c.LiabilityQty)
		}
		for _, field := range []struct {
			name string
			got  *big.Rat
			sum  *big.Rat
		}{
			{"asset_qty", agg.AssetQty, sumQty},
			{"liability_qty", agg.LiabilityQty, sumLiab},
		} {
			diff := new(big.Rat).Sub(RatOrNil(field.got), RatOrNil(field.sum))
			if new(big.Rat).Abs(diff).Cmp(aggQtyTol) > 0 {
				miss("net_group_aggregate_mismatch:" + g + ":" + field.name)
				break
			}
		}
	}
	return out
}
