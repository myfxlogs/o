package perfnav

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// earnrecon_flow.go —— Earn epoch 本金流逐流核验（CTO 四轮②
// +五轮+六轮+FIX §3.5 裁定拆件）：逐流 asset/ts/direction/
// qty/flow_key/evidence_ref 要素（EvidenceRef 非唯一锚但
// trim 必填非空——FlowKey 是经济身份不替代出处说明，
// CTO 八轮预审②）；
// 净额仅派生=Σin−Σout 交叉校验；流 ts 只允许落在
// (epochTS, inventoryCutoffTS] 本金窗内——窗外流不属本
// epoch 面，计入=错扣/错加回；FlowKey=venue 原生经济键
// （bill_id 规范形）唯一防同经济流双扣（type130/131 划转
// 腿禁传归 collector，混入由 R1 闭环兜底）；FlowEvidenceRef
// 集合级扫描证据零流/有流同必填；PrincipalFlows canonical
// sort（TS→FlowKey→Direction→Qty）保 hash 换序稳定。

// resolveEarnFlows 逐流本金流核验+净额派生+canonical 排序
// （CTO 四轮②+六轮+八轮预审裁定）：
//   - 每流 asset=目标币种/ts 非零/direction∈{in,out}/qty>0/
//     flow_key trim 后非空唯一/evidence_ref trim 后非空——
//     缺一=输入污染显式拒（FlowKey 是经济身份不替代出处
//     说明，CTO 八轮预审②）；
//   - 流窗闸：epochTS < flow.ts <= cutoffTS——窗外流=非本
//     epoch 本金面，fail-closed 显式拒（collector 须先按窗
//     过滤并留机器可读过滤证据，禁静默混入）；
//   - flow_key 唯一——重复=同经济流双扣险 fail-closed
//     显式拒；
//   - 净额仅派生=Σin−Σout——手喂 NetPrincipalFlow 无明细=不
//     充分证据显式拒；NetPrincipalFlow 非 nil 时须=派生净额
//     （不一致=输入矛盾显式拒）；
//   - ZeroFlowVerified 与逐流明细互斥——并存=输入矛盾显式拒；
//   - 声明面（zero_verified/flows 非空）只是待验输入——
//     PrincipalQtyProven 由 R1 前向锚闭环独立裁决（FIX §3.2）；
//   - 返回 flows=canonical 排序副本（TS→FlowKey→Direction
//     →Qty）——落 EarnEpochRecon.PrincipalFlows 后随
//     earn_recon jsonb+snapshot_hash 序列化，换序必同 hash。
func resolveEarnFlows(flow EarnFlowCheck, asset string, epochTS, cutoffTS time.Time) (net *big.Rat, flows []EarnPrincipalFlow, proven bool, err error) {
	seen := map[string]bool{}
	for i, f := range flow.Flows {
		fa := strings.ToUpper(strings.TrimSpace(f.Asset))
		if fa == "" {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] asset 缺席——逐流币种身份必填", i)
		}
		if fa != asset {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] asset=%s 与 recon asset=%s 不一致——异币流显式拒", i, f.Asset, asset)
		}
		if f.TS.IsZero() {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] ts 零值——流时点必填", i)
		}
		// 流窗闸（CTO 六轮①）：仅 (epochTS, cutoffTS] 本金窗内
		// 流可扣——epoch 前申购/赎回与 cutoff 后流均不属本
		// epoch 数量面；申购 bill 时刻≠结算行时刻但仍须落窗。
		if !f.TS.After(epochTS) || f.TS.After(cutoffTS) {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] ts=%s 窗外 (epoch=%s,cutoff=%s]——非本 epoch 本金面 fail-closed 拒",
				i, f.TS.UTC().Format("2006-01-02T15:04:05Z"),
				epochTS.UTC().Format("2006-01-02T15:04:05Z"),
				cutoffTS.UTC().Format("2006-01-02T15:04:05Z"))
		}
		if f.Direction != EarnFlowIn && f.Direction != EarnFlowOut {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] direction=%q 非 in|out", i, f.Direction)
		}
		if f.Qty == nil || f.Qty.Sign() <= 0 {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] qty 非正/nil——本金量必填", i)
		}
		// FlowKey=venue 原生经济键（FIX §3.5——bill_id 规范形）
		// 唯一性锚：同经济流重复/分页重叠双扣 fail-closed；
		// type130/131 划转腿禁传由 collector 保证，domain 靠
		// R1 闭环兜底（混入亦断）。
		fk := strings.TrimSpace(f.FlowKey)
		if fk == "" {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] flow_key 缺席/空白——venue 原生经济键必填", i)
		}
		// 逐流 evidence_ref 必填（CTO 八轮预审②——原硬验收仍
		// 有效：FlowKey 是经济身份不替代出处说明；trim 非空）。
		ev := strings.TrimSpace(f.EvidenceRef)
		if ev == "" {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] evidence_ref 缺席/空白——逐流出处证据必填（bill/cashflow 锚）", i)
		}
		if seen[fk] {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] flow_key=%q 重复——同经济流双扣险显式拒",
				i, fk)
		}
		seen[fk] = true
		if net == nil {
			net = new(big.Rat)
		}
		signed := new(big.Rat).Set(f.Qty)
		if f.Direction == EarnFlowOut {
			signed.Neg(signed)
		}
		net.Add(net, signed)
		fc := f
		fc.FlowKey = fk
		fc.EvidenceRef = ev // canonical——trim 后落账
		fc.TS = f.TS.UTC()  // canonical——同一瞬时不同时区同字节（FIX §6）
		flows = append(flows, fc)
	}
	// FlowEvidenceRef 集合级扫描证据——零流核验/逐流明细两种
	// 声明情形都必填（FIX §3.5——窗口/分页/条数；空白=扫描完
	// 备性无证 fail-closed）。完全空声明（无 zero_verified 无
	// 明细）=无声明输入，由 R1 闭环独立裁决，不在此拒。
	if (flow.ZeroFlowVerified || len(flow.Flows) > 0) &&
		strings.TrimSpace(flow.FlowEvidenceRef) == "" {
		return nil, nil, false, fmt.Errorf("perfnav: earn recon flow_flow_evidence_ref 缺席/空白——集合级扫描证据必填（零流/有流同要求）")
	}
	if flow.ZeroFlowVerified && len(flow.Flows) > 0 {
		return nil, nil, false, fmt.Errorf("perfnav: earn recon flow 矛盾——zero_verified 与逐流明细并存")
	}
	if flow.NetPrincipalFlow != nil {
		if len(flow.Flows) == 0 {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow 净额 %s 无逐流明细——净额+单ref不充分证据显式拒",
				RatDecimal(flow.NetPrincipalFlow, 18))
		}
		if net == nil || net.Cmp(flow.NetPrincipalFlow) != 0 {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow 净额 %s 与明细派生 %s 不一致——输入矛盾显式拒",
				RatDecimal(flow.NetPrincipalFlow, 18), RatDecimal(net, 18))
		}
	}
	// canonical 排序（CTO 六轮③）——PrincipalFlows 落 earn_recon
	// jsonb+snapshot_hash，入参序不得影响序列化结果。
	sort.Slice(flows, func(i, j int) bool {
		a, b := flows[i], flows[j]
		if !a.TS.Equal(b.TS) {
			return a.TS.Before(b.TS)
		}
		if a.FlowKey != b.FlowKey {
			return a.FlowKey < b.FlowKey
		}
		if a.Direction != b.Direction {
			return a.Direction < b.Direction
		}
		return a.Qty.Cmp(b.Qty) < 0
	})
	proven = (flow.ZeroFlowVerified && strings.TrimSpace(flow.FlowEvidenceRef) != "") || len(flow.Flows) > 0
	_ = proven // 声明面——proven 与否由 R1 闭环裁决（FIX §3.2）
	return net, flows, proven, nil
}
